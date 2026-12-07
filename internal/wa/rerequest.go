package wa

import (
	"errors"
	"os"
	"strings"
)

// RerequestFromPhone says whether a message this device could not decrypt is
// asked back from the primary phone. It is on unless WACLI_REREQUEST_FROM_PHONE
// is 0, false, no or off. Each answer from the phone can show the person a
// "sync completed" notification (seen on iPhone), so a program that keeps
// sync running may prefer the gap to the notifications.
func RerequestFromPhone() bool {
	return envSwitch("WACLI_REREQUEST_FROM_PHONE")
}

// AppStateRecoveryFromPhone says whether wacli may ask the primary phone for
// an app state recovery snapshot (PeerDataOperationRequest
// COMPANION_SYNCD_SNAPSHOT_FATAL_RECOVERY) when a collection cannot be
// rebuilt from the server. It is on unless WACLI_APPSTATE_RECOVERY_FROM_PHONE
// is 0, false, no or off. With it off, the full sync from the server is
// still attempted; only the request to the phone is skipped.
func AppStateRecoveryFromPhone() bool {
	return envSwitch("WACLI_APPSTATE_RECOVERY_FROM_PHONE")
}

// ErrAppStateRecoveryFromPhoneOff is returned instead of sending an app state
// recovery request when WACLI_APPSTATE_RECOVERY_FROM_PHONE turns it off.
var ErrAppStateRecoveryFromPhoneOff = errors.New("asking the phone for an app state recovery snapshot is off (WACLI_APPSTATE_RECOVERY_FROM_PHONE)")

// envSwitch is on unless the variable is 0, false, no or off.
func envSwitch(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "false", "no", "off":
		return false
	}
	return true
}
