package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/nestai-tools/genesis/analysis"
)

// Only decode the answer fields. Reasoning deltas never reach the workspace.
type chatMessage struct {
	Content  string            `json:"content"`
	Refusal  string            `json:"refusal"`
	Tools    []json.RawMessage `json:"tool_calls"`
	Function any               `json:"function_call"`
}
type chatChoice struct {
	Index   int         `json:"index"`
	Finish  string      `json:"finish_reason"`
	Message chatMessage `json:"message"`
	Delta   chatMessage `json:"delta"`
}
type chatResult struct {
	Error   any          `json:"error"`
	Choices []chatChoice `json:"choices"`
	Usage   *struct {
		Prompt     int `json:"prompt_tokens"`
		Completion int `json:"completion_tokens"`
	} `json:"usage"`
}

func readChatStream(r io.Reader, dst *chatResult) error {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 8192), 1<<20)
	var text strings.Builder
	var result chatChoice
	for scan.Scan() {
		data, ok := bytes.CutPrefix(scan.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if bytes.Equal(data, []byte("[DONE]")) {
			if result.Finish == "" {
				break
			}
			result.Message.Content = text.String()
			dst.Choices = []chatChoice{result}
			return nil
		}
		var event chatResult
		if json.Unmarshal(data, &event) != nil {
			return fmt.Errorf("%w: api: invalid chat event", analysis.ErrTemporaryProvider)
		}
		if event.Error != nil {
			return fmt.Errorf("%w: api: chat streaming failed", analysis.ErrTemporaryProvider)
		}
		if event.Usage != nil {
			dst.Usage = event.Usage
			if len(event.Choices) == 0 {
				continue
			}
		}
		if len(event.Choices) != 1 || event.Choices[0].Index != 0 || result.Finish != "" {
			return errors.New("api: unexpected chat stream sequence")
		}
		ch := event.Choices[0]
		if ch.Delta.Refusal != "" || len(ch.Delta.Tools) > 0 || ch.Delta.Function != nil {
			return errors.New("api: refused or unexpected tool response")
		}
		text.WriteString(ch.Delta.Content)
		result.Finish = ch.Finish
	}
	return fmt.Errorf("%w: api: incomplete chat stream", analysis.ErrTemporaryProvider)
}
