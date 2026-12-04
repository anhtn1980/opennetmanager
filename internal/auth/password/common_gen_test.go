package password

import (
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// This file is the source of common_passwords.txt (see COMMON_PASSWORDS.md).
// Regenerate with: go test ./internal/auth/password -run CommonList -update

var update = flag.Bool("update", false, "rewrite common_passwords.txt")

// Words that predictable passwords are built from.
const commonWords = `password passw0rd p@ssword p@ssw0rd pa$$word pa55word passwort
motdepasse contrasena matkhau admin admin@ administrator adm1n root toor user
guest test testing demo default system sysadmin superuser manager support
service operator supervisor welcome welc0me letmein changeme changethis
ch@ngeme secret login access master server router switch firewall gateway
network netadmin netw0rk internet wireless cisco mikrotik ubiquiti juniper
fortinet fortigate huawei opennetmanager netmanager monitor monitoring
security computer company office qwerty qwertyui qwertyuiop qwerty123 asdfgh
asdfghjkl zxcvbn zxcvbnm 1qaz2wsx qazwsx abc abcd abc123 abcd1234 iloveyou
sunshine princess football baseball basketball superman batman dragon monkey
shadow trustno1 whatever freedom starwars pokemon michael jennifer summer
winter spring autumn january february march april may june july august
september october november december monday friday vietnam hanoi saigon
anhyeuem`

// Endings commonly appended to reach a length or satisfy composition rules.
const commonSuffixes = `1 12 123 1234 12345 123456 1234567 12345678 123456789
1234567890 123123 123321 111111 000000 654321 987654321 ! !! !!! !@# !@#$
!@#$% @123 @1234 @12345 @123456 #123 #1234 _123 -123 .123 1! 12! 123! 1234!
12345! 123456! 123!@# 1234!@# @123! @1234! 2022 2023 2024 2025 2026 2027
2028 2029 2030 2022! 2023! 2024! 2025! 2026! 2027! 2028! 2029! 2030! @2023
@2024 @2025 @2026 @2027 @2028 @2029 @2030 #2024 #2025 #2026 #2027 20242024
20252025 20262026 20272027`

// Whole passwords: keyboard walks, alphabet runs and well-known phrases.
const commonPhrases = `qwertyuiop12 qwertyuiop[] qwertyuiopasdfghjkl
qwertyuiopasdfghjklzxcvbnm asdfghjklqwerty zxcvbnmasdfghjkl 1qaz2wsx3edc
1qaz2wsx3edc4rfv 1qazxsw23edc !qaz2wsx#edc zaq12wsxcde3 q1w2e3r4t5y6
q1w2e3r4t5y6u7 1q2w3e4r5t6y 1q2w3e4r5t6y7u 1q2w3e4r5t6y7u8i9o0p
123qweasdzxc qweasdzxc123 qwe123qwe123 asdasdasdasd qweqweqweqwe
abcdefghijkl abcdefghijklm abcdefghijklmnop abcdefghijklmnopqrstuvwxyz
abc123abc123 abcabcabcabc abcd1234abcd aa1234567890 a1b2c3d4e5f6
123456789abc 123456789123
123123123123 123412341234 123456123456 112233445566 121212121212
123456654321 147258369147 159753159753 987654321098 iloveyouforever
iloveyousomuch iloveyou4ever letmeinletmein letmeinplease welcometothejungle
trustno1trustno1 thisismypassword mypassword123 mysecretpassword
nopassword123 correcthorsebatterystaple tobeornottobe changemeplease
pleasechangeme adminadminadmin passwordpassword`

// buildCommonList returns the sorted list; entries shorter than MinLength are
// left out because the length rule already rejects them.
func buildCommonList() []string {
	var all []string
	words := strings.Fields(commonWords)
	for _, w := range words {
		all = append(all, w, w+w, w+w+w, w+"password", "my"+w+"123", w+"admin123", w+"@admin123")
		for _, s := range strings.Fields(commonSuffixes) {
			all = append(all, w+s)
		}
	}
	all = append(all, strings.Fields(commonPhrases)...)
	for n := MinLength; n <= 20; n++ {
		for _, c := range "abcdefghijklmnopqrstuvwxyz0123456789!@#$*." {
			all = append(all, strings.Repeat(string(c), n))
		}
		all = append(all,
			strings.Repeat("1234567890", 2)[:n],
			strings.Repeat("0123456789", 2)[:n],
			strings.Repeat("9876543210", 2)[:n])
	}
	all = slices.DeleteFunc(all, func(s string) bool { return utf8.RuneCountInString(s) < MinLength })
	slices.Sort(all)
	return slices.Compact(all)
}

func TestCommonListMatchesItsSource(t *testing.T) {
	want := strings.Join(buildCommonList(), "\n") + "\n"
	if *update {
		if err := os.WriteFile("common_passwords.txt", []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	// A checkout may convert line endings.
	if got := strings.ReplaceAll(commonList, "\r\n", "\n"); got != want {
		t.Fatal("common_passwords.txt differs from its source; run: go test ./internal/auth/password -run CommonList -update")
	}
	for _, s := range buildCommonList() {
		if s != strings.ToLower(s) {
			t.Errorf("entry %q is not lower case; it can never match", s)
		}
	}
	t.Logf("%d entries", len(commonSet()))
}
