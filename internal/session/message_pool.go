// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// ExpandRequestMessages reads a session JSONL stream from r and writes an
// expanded JSONL stream to w where compact llm_request records carrying
// message_refs are reconstructed back to inline messages arrays and
// message_blob records are omitted. Legacy records pass through unchanged.
func ExpandRequestMessages(r io.Reader, w io.Writer) error {
	br := bufio.NewReader(r)
	bw := bufio.NewWriter(w)
	blobs := make(map[int]json.RawMessage)
	lineNo := 0

	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			lineNo++
			trimmed := bytes.TrimSuffix(line, []byte{'\n'})
			trimmed = bytes.TrimSuffix(trimmed, []byte{'\r'})
			if len(trimmed) > 0 {
				var header struct {
					Type string `json:"type"`
				}
				if json.Unmarshal(trimmed, &header) == nil {
					if header.Type == "message_blob" {
						var blob struct {
							ID      *int            `json:"id"`
							Message json.RawMessage `json:"message"`
						}
						if uErr := json.Unmarshal(trimmed, &blob); uErr != nil {
							return fmt.Errorf("line %d: decode message_blob: %w", lineNo, uErr)
						}
						if blob.ID == nil || len(blob.Message) == 0 {
							return fmt.Errorf("line %d: message_blob missing id or message", lineNo)
						}
						var msgObj map[string]json.RawMessage
						if uErr := json.Unmarshal(blob.Message, &msgObj); uErr != nil || msgObj == nil {
							return fmt.Errorf("line %d: message_blob message must be a JSON object", lineNo)
						}
						if _, exists := blobs[*blob.ID]; exists {
							return fmt.Errorf("line %d: duplicate message_blob id %d", lineNo, *blob.ID)
						}
						blobs[*blob.ID] = append(json.RawMessage(nil), blob.Message...)
						if err != nil {
							if errors.Is(err, io.EOF) {
								break
							}
							return err
						}
						continue
					}
					if header.Type == "llm_request" {
						var rec map[string]json.RawMessage
						if uErr := json.Unmarshal(trimmed, &rec); uErr != nil {
							return fmt.Errorf("line %d: decode llm_request: %w", lineNo, uErr)
						}
						if rawRefs, hasRefs := rec["message_refs"]; hasRefs {
							var refs []int
							if uErr := json.Unmarshal(rawRefs, &refs); uErr != nil || refs == nil {
								if uErr != nil {
									return fmt.Errorf("line %d: decode message_refs: %w", lineNo, uErr)
								}
								return fmt.Errorf("line %d: llm_request message_refs must not be null", lineNo)
							}
							expanded, expandErr := expandLLMRequestRecord(lineNo, rec, refs, blobs)
							if expandErr != nil {
								return expandErr
							}
							if _, writeErr := bw.Write(expanded); writeErr != nil {
								return writeErr
							}
							if writeErr := bw.WriteByte('\n'); writeErr != nil {
								return writeErr
							}
							if err != nil {
								if errors.Is(err, io.EOF) {
									break
								}
								return err
							}
							continue
						}
					}
				}
			}
			if _, writeErr := bw.Write(line); writeErr != nil {
				return writeErr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
	}
	return bw.Flush()
}

func expandLLMRequestRecord(lineNo int, rec map[string]json.RawMessage, refs []int, blobs map[int]json.RawMessage) ([]byte, error) {
	msgs := make([]json.RawMessage, len(refs))
	for i, id := range refs {
		msg, ok := blobs[id]
		if !ok {
			return nil, fmt.Errorf("line %d: llm_request references missing message_blob id %d", lineNo, id)
		}
		msgs[i] = msg
	}
	msgsJSON, err := json.Marshal(msgs)
	if err != nil {
		return nil, fmt.Errorf("line %d: marshal expanded messages: %w", lineNo, err)
	}
	delete(rec, "message_refs")
	rec["messages"] = msgsJSON
	return json.Marshal(rec)
}
