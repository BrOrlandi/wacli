package wa

import (
	"context"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestRewriteAppStateChatJIDForLID(t *testing.T) {
	pn := types.JID{User: "552123540165", Server: types.DefaultUserServer}
	lid := types.JID{User: "1234567890", Server: types.HiddenUserServer}
	group := types.JID{User: "1203630001", Server: types.GroupServer}

	resolve := func(_ context.Context, _ *whatsmeow.Client, jid types.JID) types.JID {
		if jid == pn {
			return lid
		}
		return jid
	}

	migrated := &whatsmeow.Client{Store: &waStore.Device{LIDMigrationTimestamp: 1700000000}}
	unmigrated := &whatsmeow.Client{Store: &waStore.Device{LIDMigrationTimestamp: 0}}

	if got := rewriteAppStateChatJIDForLID(context.Background(), migrated, pn, resolve); got != lid {
		t.Fatalf("migrated PN = %s, want %s", got, lid)
	}
	if got := rewriteAppStateChatJIDForLID(context.Background(), unmigrated, pn, resolve); got != pn {
		t.Fatalf("unmigrated PN = %s, want %s", got, pn)
	}
	if got := rewriteAppStateChatJIDForLID(context.Background(), migrated, group, resolve); got != group {
		t.Fatalf("migrated group = %s, want %s", got, group)
	}
}

func TestAlignMessageKeyForTarget(t *testing.T) {
	pn := types.JID{User: "552123540165", Server: types.DefaultUserServer}
	lid := types.JID{User: "1234567890", Server: types.HiddenUserServer}
	group := types.JID{User: "1203630001", Server: types.GroupServer}

	resolve := func(_ context.Context, _ *whatsmeow.Client, jid types.JID) types.JID {
		if jid == pn {
			return lid
		}
		return jid
	}
	migrated := &whatsmeow.Client{Store: &waStore.Device{LIDMigrationTimestamp: 1700000000}}

	t.Run("DM rewrites RemoteJID to LID and clears Participant", func(t *testing.T) {
		orig := &waCommon.MessageKey{
			RemoteJID:   proto.String(pn.String()),
			FromMe:      proto.Bool(true),
			ID:          proto.String("MSG1"),
			Participant: proto.String("551199999999@s.whatsapp.net"),
		}
		got := alignMessageKeyForTarget(context.Background(), migrated, lid, orig, resolve)
		if got.GetRemoteJID() != lid.String() {
			t.Fatalf("RemoteJID = %q, want %q", got.GetRemoteJID(), lid.String())
		}
		if got.Participant != nil {
			t.Fatalf("Participant = %q, want nil for DM", got.GetParticipant())
		}
		if orig.GetRemoteJID() != pn.String() {
			t.Fatalf("original key was mutated: %q", orig.GetRemoteJID())
		}
	})

	t.Run("Group preserves and LID-rewrites Participant", func(t *testing.T) {
		orig := &waCommon.MessageKey{
			RemoteJID:   proto.String(group.String()),
			FromMe:      proto.Bool(false),
			ID:          proto.String("MSG2"),
			Participant: proto.String(pn.String()),
		}
		got := alignMessageKeyForTarget(context.Background(), migrated, group, orig, resolve)
		if got.GetRemoteJID() != group.String() {
			t.Fatalf("RemoteJID = %q, want %q", got.GetRemoteJID(), group.String())
		}
		if got.GetParticipant() != lid.String() {
			t.Fatalf("Participant = %q, want %q", got.GetParticipant(), lid.String())
		}
	})
}
