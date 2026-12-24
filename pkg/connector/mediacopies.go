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
)

// WhatsApp sends a photo or video first in standard quality and then, as
// linked messages, further copies of the same picture.

// isBetterMediaCopy tells whether the linked message replaces the first one.
func isBetterMediaCopy(assocType waE2E.MessageAssociation_AssociationType) bool {
	switch assocType {
	case waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD,
		waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_STREAMED_HD_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_ORIGINAL_VIDEO_DUAL_UPLOAD,
		waE2E.MessageAssociation_ORIGINAL_IMAGE_DUAL_UPLOAD:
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
	if !isBetterMediaCopy(assocType) && !isAlternativeMediaCopy(assocType) {
		return false
	}
	_, hasParent := historyIDs[association.GetParentMessageKey().GetID()]
	return hasParent
}
