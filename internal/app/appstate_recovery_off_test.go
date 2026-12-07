package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openclaw/wacli/internal/out"
	"github.com/openclaw/wacli/internal/wa"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// eventLogString reads a lockedBuffer (contact_save_coverage_test.go).
func eventLogString(b *lockedBuffer) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// eventsNamed returns the data of every event with that name (a warning's
// code counts as its name).
func eventsNamed(t *testing.T, log string, name string) []map[string]any {
	t.Helper()
	var outEvents []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if line == "" {
			continue
		}
		var ev struct {
			Event string         `json:"event"`
			Data  map[string]any `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("event line %q: %v", line, err)
		}
		if ev.Event == name || (ev.Event == "warning" && ev.Data["code"] == name) {
			outEvents = append(outEvents, ev.Data)
		}
	}
	return outEvents
}

func TestAppStateRecoveryOffSkipsPhoneRequestAfterFullSyncFails(t *testing.T) {
	t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", "0")
	a := newTestApp(t)
	var log lockedBuffer
	a.opts.Events = out.NewEventWriter(&log, true)
	var fullSyncs, recoveryCalls atomic.Int32
	f := &appStateContextWA{fakeWA: newFakeWA()}
	f.fetchAppState = func(_ context.Context, _ string, fullSync, _ bool) error {
		if fullSync {
			fullSyncs.Add(1)
		}
		return appstate.ErrMismatchingLTHash
	}
	f.requestAppStateRecovery = func(context.Context, string) (types.MessageID, error) {
		recoveryCalls.Add(1)
		return "req", nil
	}
	a.wa = f

	var recoveries sync.Map
	name := string(appstate.WAPatchRegularLow)
	recoveries.Store(name, struct{}{})
	start := time.Now()
	a.recoverAppStateCollection(t.Context(), name, &recoveries, 5*time.Second)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("recovery took %v; with the phone request off it must not wait", elapsed)
	}
	if fullSyncs.Load() != 1 {
		t.Fatalf("full syncs = %d, want 1 (the server is still tried)", fullSyncs.Load())
	}
	if recoveryCalls.Load() != 0 {
		t.Fatalf("recovery requests to the phone = %d, want 0", recoveryCalls.Load())
	}
	skipped := eventsNamed(t, eventLogString(&log), "app_state_recovery_skipped")
	if len(skipped) != 1 || skipped[0]["collection"] != name || skipped[0]["reason"] != "wait_for_primary" {
		t.Fatalf("skipped events = %+v\nlog:\n%s", skipped, eventLogString(&log))
	}
	if got := eventsNamed(t, eventLogString(&log), "app_state_recovery_requested"); len(got) != 0 {
		t.Fatalf("recovery requested events = %+v", got)
	}
}

func TestAppStateRecoveryOffSkipsBackgroundRequest(t *testing.T) {
	t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", "off")
	a := newTestApp(t)
	var log lockedBuffer
	a.opts.Events = out.NewEventWriter(&log, true)
	var recoveryCalls atomic.Int32
	f := &appStateContextWA{fakeWA: newFakeWA()}
	f.requestAppStateRecovery = func(context.Context, string) (types.MessageID, error) {
		recoveryCalls.Add(1)
		return "req", nil
	}
	a.wa = f
	a.requestBackgroundAppStateRecovery(t.Context(), appstate.WAPatchRegular, 1)
	a.requestBackgroundAppStateRecovery(t.Context(), appstate.WAPatchRegular, 2)
	if recoveryCalls.Load() != 0 {
		t.Fatalf("background recovery requests = %d, want 0", recoveryCalls.Load())
	}
	skipped := eventsNamed(t, eventLogString(&log), "app_state_recovery_skipped")
	if len(skipped) != 2 || skipped[0]["reason"] != "background" || skipped[0]["collection"] != string(appstate.WAPatchRegular) {
		t.Fatalf("skipped events = %+v", skipped)
	}
}

func TestAppStateRecoveryOffFailsFastWithSentinel(t *testing.T) {
	t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", "0")
	a := newTestApp(t)
	f := newFakeWA()
	a.wa = f
	evts, late, err := a.waitForPrimaryAppStateRecovery(t.Context(), appstate.WAPatchRegularHigh, func(types.MessageID) {
		t.Fatal("onRequested called with the request off")
	})
	if evts != nil || late != nil || !errors.Is(err, wa.ErrAppStateRecoveryFromPhoneOff) {
		t.Fatalf("got %v, %v, %v", evts, late, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.appStateRecoveries) != 0 {
		t.Fatalf("recoveries = %v", f.appStateRecoveries)
	}
}

func TestAppStateRecoveryOnByDefaultStillRequests(t *testing.T) {
	t.Setenv("WACLI_APPSTATE_RECOVERY_FROM_PHONE", "")
	a := newTestApp(t)
	f := newFakeWA()
	a.wa = f
	a.requestBackgroundAppStateRecovery(t.Context(), appstate.WAPatchRegular, 1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.appStateRecoveries) != 1 {
		t.Fatalf("recoveries = %v, want one (upstream behaviour)", f.appStateRecoveries)
	}
}

func TestPeerProtocolMessagesAndHistoryNotificationsAreReported(t *testing.T) {
	a := newTestApp(t)
	a.wa = newFakeWA()
	var log lockedBuffer
	a.opts.Events = out.NewEventWriter(&log, true)
	own := types.NewADJID("15550000001", 0, 0)
	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: own.ToNonAD(), Sender: own, IsFromMe: true},
		ID:            "3EB0PEER0001", Category: "peer", Timestamp: time.Unix(1_800_000_000, 0),
	}
	share := &events.Message{Info: info, Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_APP_STATE_SYNC_KEY_SHARE.Enum(),
		AppStateSyncKeyShare: &waE2E.AppStateSyncKeyShare{Keys: []*waE2E.AppStateSyncKey{
			{KeyID: &waE2E.AppStateSyncKeyId{KeyID: []byte{0, 1, 0xab}}},
		}},
	}}}
	a.notePeerProtocolMessage(share)
	resp := &events.Message{Info: info, Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_PEER_DATA_OPERATION_REQUEST_RESPONSE_MESSAGE.Enum(),
		PeerDataOperationRequestResponseMessage: &waE2E.PeerDataOperationRequestResponseMessage{
			PeerDataOperationRequestType: waE2E.PeerDataOperationRequestType_COMPANION_SYNCD_SNAPSHOT_FATAL_RECOVERY.Enum(),
			StanzaID:                     proto.String("3EB0REQ00001"),
		},
	}}}
	a.notePeerProtocolMessage(resp)
	// A revoke made from the phone in someone's chat is not peer traffic.
	revoke := &events.Message{Info: types.MessageInfo{
		MessageSource: types.MessageSource{Chat: types.NewJID("15550000002", types.DefaultUserServer), Sender: own, IsFromMe: true},
		ID:            "3EB0REVOKE01",
	}, Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum()}}}
	a.notePeerProtocolMessage(revoke)

	notif := &waE2E.HistorySyncNotification{SyncType: waE2E.HistorySyncType_ON_DEMAND.Enum(), ChunkOrder: proto.Uint32(3), Progress: proto.Uint32(40)}
	a.emitHistorySyncNotification(&events.Message{Info: info}, notif, false)
	a.handleHistorySync(t.Context(), SyncOptions{}, &events.HistorySync{Data: &waHistorySync.HistorySync{
		SyncType: waHistorySync.HistorySync_RECENT.Enum(), ChunkOrder: proto.Uint32(1),
	}}, new(atomic.Int64), new(atomic.Int64), func(string, string) {})

	got := eventsNamed(t, eventLogString(&log), "peer_protocol_message_received")
	if len(got) != 2 {
		t.Fatalf("peer protocol events = %+v", got)
	}
	if got[0]["type"] != "APP_STATE_SYNC_KEY_SHARE" || fmt.Sprint(got[0]["key_ids"]) != "[0001ab]" || got[0]["sender_device"] != float64(0) {
		t.Fatalf("key share = %+v", got[0])
	}
	if got[1]["peer_request_type"] != "COMPANION_SYNCD_SNAPSHOT_FATAL_RECOVERY" || got[1]["stanza_id"] != "3EB0REQ00001" {
		t.Fatalf("response = %+v", got[1])
	}
	hn := eventsNamed(t, eventLogString(&log), "history_sync_notification")
	if len(hn) != 1 || hn[0]["sync_type"] != "ON_DEMAND" || hn[0]["handled"] != false || hn[0]["chunk_order"] != float64(3) {
		t.Fatalf("history notifications = %+v", hn)
	}
	hs := eventsNamed(t, eventLogString(&log), "history_sync")
	if len(hs) != 1 || hs[0]["sync_type"] != "RECENT" {
		t.Fatalf("history_sync = %+v", hs)
	}
}
