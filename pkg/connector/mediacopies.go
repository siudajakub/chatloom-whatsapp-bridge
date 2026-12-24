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
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/event"
)

// WhatsApp sends a photo or video first in standard quality and then, as
// linked messages, further copies of the same picture.

// mediaCopyRank orders the copies that replace the first message; the one with
// the highest rank is shown. Zero is any other message.
func mediaCopyRank(assocType waE2E.MessageAssociation_AssociationType) int {
	switch assocType {
	case waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD,
		waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD:
		return 1
	case waE2E.MessageAssociation_STREAMED_HD_VIDEO_DUAL_UPLOAD:
		return 2
	case waE2E.MessageAssociation_ORIGINAL_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_ORIGINAL_IMAGE_DUAL_UPLOAD:
		return 3
	default:
		return 0
	}
}

// hasMedia tells whether a converted copy is a picture or video, not the notice
// that stands in for one that could not be downloaded or uploaded.
func hasMedia(converted *bridgev2.ConvertedMessage) bool {
	if len(converted.Parts) == 0 || converted.Parts[0].Content == nil {
		return false
	}
	switch converted.Parts[0].Content.MsgType {
	case event.MsgImage, event.MsgVideo:
		return true
	default:
		return false
	}
}

// isAlternativeMediaCopy tells whether the linked message is the same video in
// a codec that not every device plays. The first one stays.
func isAlternativeMediaCopy(assocType waE2E.MessageAssociation_AssociationType) bool {
	switch assocType {
	case waE2E.MessageAssociation_HEVC_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_AV1_VIDEO_DUAL_UPLOAD:
		return true
	default:
		return false
	}
}

func historyMessageIDs(messages []*waWeb.WebMessageInfo) map[string]struct{} {
	ids := make(map[string]struct{}, len(messages))
	for _, message := range messages {
		ids[message.GetKey().GetID()] = struct{}{}
	}
	return ids
}

// isRedundantMediaCopy tells whether a message from the history is only
// another copy of a picture that the same history already contains.
func isRedundantMediaCopy(message *waE2E.Message, historyIDs map[string]struct{}) bool {
	association := message.GetMessageContextInfo().GetMessageAssociation()
	assocType := association.GetAssociationType()
	if mediaCopyRank(assocType) == 0 && !isAlternativeMediaCopy(assocType) {
		return false
	}
	_, hasParent := historyIDs[association.GetParentMessageKey().GetID()]
	return hasParent
}
