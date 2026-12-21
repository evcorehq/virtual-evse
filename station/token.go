// SPDX-License-Identifier: MIT

package station

import (
	"errors"
	"fmt"
	"slices"
)

// ErrInvalidToken means a [Token] is empty, too long or of an unknown
// type.
var ErrInvalidToken = errors.New("station: invalid token")

// Token types of EVerest's IdTokenType (types/authorization.yaml,
// everest-core 2026.10.0). OCPP 1.6 sends only the value as idTag.
const (
	TokenCentral         = "Central"
	TokenEMAID           = "eMAID"
	TokenMacAddress      = "MacAddress"
	TokenISO14443        = "ISO14443"
	TokenISO15693        = "ISO15693"
	TokenKeyCode         = "KeyCode"
	TokenLocal           = "Local"
	TokenNoAuthorization = "NoAuthorization"
)

// maxTokenLength is the longest token value EVerest accepts (IdToken
// value, maxLength 36 in types/authorization.yaml).
const maxTokenLength = 36

// authorizationRFID is the authorization type of a card held to the
// reader.
const authorizationRFID = "RFID"

// Token is an identification token, such as an RFID card. OCPP 1.6 sends
// its value as idTag, an IdToken (CiString20Type, section 7.28), so a
// 1.6 station can only send values of 20 characters or less; EVerest
// accepts up to 36.
type Token struct {
	// Value is the token id, for example the card UID "AABBCCDD".
	Value string
	// Type is one of the Token* constants, usually [TokenISO14443].
	Type string
}

// Validate reports whether EVerest accepts the token.
func (t Token) Validate() error {
	switch {
	case t.Value == "":
		return fmt.Errorf("%w: empty value", ErrInvalidToken)
	case len(t.Value) > maxTokenLength:
		return fmt.Errorf("%w: value longer than %d", ErrInvalidToken,
			maxTokenLength)
	case !slices.Contains(tokenTypes(), t.Type):
		return fmt.Errorf("%w: type %q", ErrInvalidToken, t.Type)
	default:
		return nil
	}
}

func tokenTypes() []string {
	return []string{
		TokenCentral, TokenEMAID, TokenMacAddress, TokenISO14443,
		TokenISO15693, TokenKeyCode, TokenLocal, TokenNoAuthorization,
	}
}

// providedIDToken is auth_token_provider_API's ProvidedIdToken. The JSON
// names are EVerest's.
//
//nolint:tagliatelle // see above
type providedIDToken struct {
	IDToken           idToken `json:"id_token"`
	AuthorizationType string  `json:"authorization_type"`
	Connectors        []int   `json:"connectors"`
}

type idToken struct {
	Value string `json:"value"`
	Type  string `json:"type"`
}
