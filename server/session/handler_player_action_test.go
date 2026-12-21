package session

import (
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestPlayerActionBuildDeniedAccepted(t *testing.T) {
	pk := &packet.PlayerAction{
		EntityRuntimeID: selfEntityRuntimeID,
		ActionType:      protocol.PlayerActionBuildDenied,
		BlockPosition:   protocol.BlockPos{1, 2, 3},
		BlockFace:       1,
	}
	if err := (&PlayerActionHandler{}).Handle(pk, &Session{}, nil, nil); err != nil {
		t.Fatalf("expected denied block break to be accepted, got error: %v", err)
	}
}
