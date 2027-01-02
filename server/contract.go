package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

// Modules and the companion are installed separately. Each feature's contract
// numbers the data its module and the companion exchange. Raise it here and in
// the module together whenever that data changes, so that mismatched versions
// refuse to save instead of dropping fields that one side doesn't know.
const (
	cleaningContract = 1
	expenseContract  = 1
)

const contractHeader = "X-Plus-Contract"

// Modules released before this check send no header and use contract 1.
func checkContract(r *http.Request, current int) error {
	sent := r.Header.Get(contractHeader)
	if sent == "" {
		sent = "1"
	}
	if sent != strconv.Itoa(current) {
		return status(http.StatusPreconditionFailed)
	}
	return nil
}

// Accept exactly one JSON value and refuse fields this version would discard.
func decodeStrict(raw []byte, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil || decoder.Decode(new(any)) != io.EOF {
		return status(http.StatusBadRequest)
	}
	return nil
}
