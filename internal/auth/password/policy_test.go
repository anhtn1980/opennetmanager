package password

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestPolicy(t *testing.T) {
	acc := Account{Username: "j.doe", Email: "Jane.Doe@example.net"}
	cases := []struct {
		name, password string
		account        Account
		want           []Reason
	}{
		{"accepted", "violet-harbor-lamp", acc, nil},
		{"accepted without account", "violet-harbor-lamp", Account{}, nil},
		{"exactly 12", "vq7#mTz!r4Wk", acc, nil},
		{"11", "vq7#mTz!r4W", acc, []Reason{ReasonTooShort}},
		{"empty", "", acc, []Reason{ReasonTooShort}},
		{"12 runes in more bytes", "đồngruộngxưa", acc, nil},
		{"11 runes in over 12 bytes", "đồngruộngxư", acc, []Reason{ReasonTooShort}},
		{"emoji count as one", strings.Repeat("🔑", 11), acc, []Reason{ReasonTooShort}},
		{"invalid UTF-8", "violet-harbor\xff\xfe", acc, []Reason{ReasonInvalidEncoding}},
		{"common", "password1234", acc, []Reason{ReasonCommonPassword}},
		{"common ignores case", "PassWord@2026", acc, []Reason{ReasonCommonPassword}},
		{"keyboard walk", "1qaz2wsx3edc", acc, []Reason{ReasonCommonPassword}},
		{"digit run", "123456789012", acc, []Reason{ReasonCommonPassword}},
		{"digits then letters", "123456789abc", acc, []Reason{ReasonCommonPassword}},
		{"digits then restart", "123456789123", acc, []Reason{ReasonCommonPassword}},
		{"bare long word", "administrator", acc, []Reason{ReasonCommonPassword}},
		{"bare long word capitalised", "Administrator", acc, []Reason{ReasonCommonPassword}},
		{"product name", "opennetmanager", acc, []Reason{ReasonCommonPassword}},
		{"product name capitalised", "OpenNetManager", acc, []Reason{ReasonCommonPassword}},
		{"trailing space", "password1234 ", acc, []Reason{ReasonCommonPassword}},
		{"surrounding space", " \tPassword1234\n", acc, []Reason{ReasonCommonPassword}},
		{"spaces inside are kept", "violet harbor lamp ", acc, nil},
		{"one character", "aaaaaaaaaaaa", Account{}, []Reason{ReasonCommonPassword}},
		{"common word inside a longer one", "password1234-violet", acc, nil},
		{"contains username", "xx-J.DOE-violet", Account{Username: "j.doe"}, []Reason{ReasonContainsUsername}},
		{"part of username", "harbor.keeper", Account{Username: "the.harbor.keeper"}, []Reason{ReasonContainsUsername}},
		{"contains email", "x jane.doe@EXAMPLE.net", Account{Email: acc.Email}, []Reason{ReasonContainsEmail}},
		{"contains local part", "violet-jane.doe-lamp", acc, []Reason{ReasonContainsEmail}},
		{"part of email", "doe@example.net", Account{Email: acc.Email}, []Reason{ReasonContainsEmail}},
		{"email without @", "violet-jdoe99-lamp", Account{Email: "JDoe99"}, []Reason{ReasonContainsEmail}},
		{"domain alone is allowed", "violet-example-lamp", acc, nil},
		{"short local part ignored", "violet-harbor-lamp", Account{Email: "la@example.net"}, nil},
		{"short username ignored", "violet-harbor-lamp", Account{Username: "ab"}, nil},
		{"3 rune username", "violet-harbor-lamp", Account{Username: "bor"}, []Reason{ReasonContainsUsername}},
		{"short value is not matched as part", "harbor", Account{Username: "the.harbor"}, []Reason{ReasonTooShort}},
		{"every reason at once", "admin", Account{Username: "admin", Email: "admin@example.net"},
			[]Reason{ReasonTooShort, ReasonContainsUsername, ReasonContainsEmail}},
	}
	for _, c := range cases {
		err := Check(c.password, c.account)
		if c.want == nil {
			if err != nil {
				t.Errorf("%s: Check = %v, want nil", c.name, err)
			}
			continue
		}
		var pe *PolicyError
		if !errors.As(err, &pe) || !slices.Equal(pe.Reasons, c.want) {
			t.Errorf("%s: Check = %v, want reasons %v", c.name, err, c.want)
		}
	}
}

func TestReasonsHaveMessages(t *testing.T) {
	for _, r := range []Reason{ReasonInvalidEncoding, ReasonTooShort, ReasonCommonPassword,
		ReasonContainsUsername, ReasonContainsEmail} {
		if r.Message() == "" {
			t.Errorf("reason %s has no message", r)
		}
	}
	if !strings.Contains(ReasonTooShort.Message(), "12") || MinLength != 12 {
		t.Error("minimum length and message disagree with SEC-002")
	}
}

func TestProblemCodeIsInTheContract(t *testing.T) {
	data, err := os.ReadFile("../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Types map[string]struct {
			Status int `yaml:"status"`
		} `yaml:"x-onm-problem-types"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Types[ProblemCode].Status; got != 422 {
		t.Fatalf("problem type %q has status %d in the contract, want 422", ProblemCode, got)
	}
}
