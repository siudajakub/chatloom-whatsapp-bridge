// mautrix-whatsapp - A Matrix-WhatsApp puppeting bridge.
// Copyright (C) 2024 Tulir Asokan
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package connector

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"google.golang.org/protobuf/proto"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/event"
)

func linkedCopy(assocType waE2E.MessageAssociation_AssociationType, parent string) *waE2E.Message {
	return &waE2E.Message{MessageContextInfo: &waE2E.MessageContextInfo{
		MessageAssociation: &waE2E.MessageAssociation{
			AssociationType:  assocType.Enum(),
			ParentMessageKey: &waCommon.MessageKey{ID: proto.String(parent)},
		},
	}}
}

func TestRedundantMediaCopies(t *testing.T) {
	history := historyMessageIDs([]*waWeb.WebMessageInfo{
		{Key: &waCommon.MessageKey{ID: proto.String("first")}},
	})
	for _, test := range []struct {
		name    string
		message *waE2E.Message
		want    bool
	}{
		{"HD copy", linkedCopy(waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD, "first"), true},
		{"original copy", linkedCopy(waE2E.MessageAssociation_ORIGINAL_VIDEO_DUAL_UPLOAD, "first"), true},
		{"other codec", linkedCopy(waE2E.MessageAssociation_AV1_VIDEO_DUAL_UPLOAD, "first"), true},
		{"copy without its first message", linkedCopy(waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD, "missing"), false},
		{"album item", linkedCopy(waE2E.MessageAssociation_MEDIA_ALBUM, "first"), false},
		{"ordinary message", &waE2E.Message{Conversation: proto.String("hello")}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := isRedundantMediaCopy(test.message, history); got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestOnlyMediaReplacesTheFirstCopy(t *testing.T) {
	converted := func(kind event.MessageType) *bridgev2.ConvertedMessage {
		return &bridgev2.ConvertedMessage{Parts: []*bridgev2.ConvertedMessagePart{
			{Content: &event.MessageEventContent{MsgType: kind}},
		}}
	}
	if !hasMedia(converted(event.MsgImage)) || !hasMedia(converted(event.MsgVideo)) {
		t.Fatal("a downloaded copy replaces the first one")
	}
	if hasMedia(converted(event.MsgNotice)) || hasMedia(&bridgev2.ConvertedMessage{}) {
		t.Fatal("a failed copy does not")
	}
}
