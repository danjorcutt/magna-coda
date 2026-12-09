// magnacoda-reader: read-only helper for the 30-minute quickstart.
// Standard library only. It never signs or sends anything.
//
//	go run . task 1              # TaskJSON(1)
//	go run . rep g1...           # ReputationJSON(address)
//	go run . fingerprint FILE    # SHA-256 hex of a deliverable, for CompleteTask
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

const (
	rpc = "https://rpc.onyx.testnets.gno.land:443"
	pkg = "gno.land/r/g1pzn6rn8q0pfmq4xje4j8086ncnldavyz8skgp3/magnacoda_v3"
)

// qeval runs a read-only vm/qeval query, e.g. `TaskJSON(1)`, with a few retries.
func qeval(expr string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "abci_query",
		"params": map[string]string{
			"path": "vm/qeval",
			"data": base64.StdEncoding.EncodeToString([]byte(pkg + "." + expr)),
		},
	})
	var lastErr error
	for i := 0; i < 4; i++ {
		client := http.Client{Timeout: 12 * time.Second}
		resp, err := client.Post(rpc, "application/json", bytes.NewReader(body))
		if err == nil {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			type base struct {
				Data  string `json:"Data"`
				Error any    `json:"Error"`
			}
			var out struct {
				Result struct {
					Response struct {
						base
						ResponseBase base `json:"ResponseBase"`
					} `json:"response"`
				} `json:"result"`
			}
			if err = json.Unmarshal(raw, &out); err == nil {
				rb := out.Result.Response.ResponseBase
				if rb.Data == "" && rb.Error == nil {
					rb = out.Result.Response.base
				}
				if rb.Error != nil {
					return "", fmt.Errorf("realm returned an error")
				}
				data, derr := base64.StdEncoding.DecodeString(rb.Data)
				return string(data), derr
			}
		}
		lastErr = err
		time.Sleep(time.Duration(i+1) * 600 * time.Millisecond)
	}
	return "", lastErr
}

// unwrap turns `("{...}" string)` into the JSON text inside.
var strReply = regexp.MustCompile(`^\(("(?:[^"\\]|\\.)*")\s+string\)`)

func unwrap(reply string) (string, error) {
	m := strReply.FindStringSubmatch(reply)
	if m == nil {
		return "", fmt.Errorf("unexpected reply: %q", reply)
	}
	return strconv.Unquote(m[1])
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: task <id> | rep <g1addr> | fingerprint <file>")
		os.Exit(2)
	}
	var expr string
	switch os.Args[1] {
	case "task":
		expr = "TaskJSON(" + os.Args[2] + ")"
	case "rep":
		expr = `ReputationJSON(address("` + os.Args[2] + `"))`
	case "fingerprint":
		data, err := os.ReadFile(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		sum := sha256.Sum256(data)
		fmt.Println(hex.EncodeToString(sum[:]))
		return
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(2)
	}
	reply, err := qeval(expr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "query failed:", err)
		os.Exit(1)
	}
	js, err := unwrap(reply)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, []byte(js), "", "  ") != nil {
		fmt.Println(js)
		return
	}
	fmt.Println(pretty.String())
}
