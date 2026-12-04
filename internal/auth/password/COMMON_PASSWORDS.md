# Bundled common-password list

`common_passwords.txt` is embedded in the binary and checked offline by `Check`
(SPEC-004 SEC-002). Entries are lower case, one per line, each at least 12
characters long (shorter passwords are already rejected by the length rule).
Matching ignores case and leading or trailing white space, and is otherwise
exact: the whole password must equal an entry.

## Source
Written for this repository (CARD-M1-21). It is **not** copied or derived from
any third-party word list or breach corpus. The words, endings and phrases it is
built from are in `common_gen_test.go`; the file is their combination.

Regenerate after editing the source:

```
go test ./internal/auth/password -run CommonList -update
```

The same test fails if the file and its source differ.

## License
Apache-2.0, like the rest of the repository (see `LICENSE`). No third-party
attribution is required.

## Limitation
The list covers predictable constructions (word plus ending, keyboard walks,
digit and character runs). It is not frequency-ranked from real leaks and will
miss passwords that a corpus-based list would catch. Replacing it with such a
corpus needs a decision on its source and license.
