# go-imap, as inua carries it

This is github.com/emersion/go-imap/v2 at v2.0.0-beta.8 (MIT, see
LICENSE), with one patch. inua's go.mod points at it with a `replace`.
The command-line tools (cmd/) and the tests are left out. To take a new
go-imap, copy the module over this again and put the patch back, or drop
this copy once go-imap reads such a part itself.

## Patched: imapclient/fetch.go

- A message part (message/rfc822 or message/global) with no
  parenthesis where its envelope should be is read as an opaque part.
  Such a part goes on, after its size, with its envelope, its structure
  and its lines; Gmail gives an encoded one (the returned message of a
  bounce, message/global in base64) with only the extension's fields
  there: `("MESSAGE" "GLOBAL" NIL NIL NIL "BASE64" 8936 NIL NIL NIL)`.
  go-imap failed on it with `in body-type-1part: imapwire: expected '(',
  got "N"`, and as Mail fetches the structure of many messages at once,
  the whole mailbox stopped syncing. Those fields are now read as any
  part's extension; the part's MessageRFC822 is nil. `readEnvelope` is
  split so the envelope can be read after its parenthesis
  (`readEnvelopeFields`).
- inua's regression tests: internal/apps/mail/bodystructure_test.go (the
  bounce's shape, and a message part as servers usually give it).

## go.mod: go 1.26.10

The `go` line is inua's, not upstream's (`go 1.18`). Go before 1.26.10 does not
refuse certificates from the compromised eMudhra intermediate in
crypto/x509 (CVE-2026-111943). In inua's build the root go.mod's `go`
line decides the toolchain, but this copy is a module of its own and can
be built alone, so it asks for the fixed Go too: an older Go then fetches
1.26.10 or stops, instead of building with the fault. The code is
unchanged; go-imap reaches crypto/x509 through crypto/tls.
Keep the line at inua's root go.mod's or later when taking a new copy.
