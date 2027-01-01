// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"crypto/sha256"
	"encoding/json"
)

// messagePool deduplicates persisted request messages within a single session
// JSONL file. Each unique serialized message is written once as a message_blob
// record and referenced by integer id from llm_request.message_refs.
type messagePool struct {
	nextID int
	ids    map[[32]byte]int
}

func newMessagePool() *messagePool {
	return &messagePool{ids: make(map[[32]byte]int)}
}

// encodedMessage pairs a serialized request message with its content digest.
type encodedMessage struct {
	digest [32]byte
	raw    json.RawMessage
}

func encodeMessages(msgs []requestMessage) ([]encodedMessage, error) {
	out := make([]encodedMessage, len(msgs))
	for i, m := range msgs {
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		out[i] = encodedMessage{
			digest: sha256.Sum256(raw),
			raw:    raw,
		}
	}
	return out, nil
}
