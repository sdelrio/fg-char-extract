# Raw Fantasy Grounds reference data

`db-2-chars-fistson-raw.xml` and `db-2-chars-healman-raw.xml` are raw Fantasy
Grounds character blocks supplied with issue #83, taken from a
`release="11|CoreRPG:8"` campaign. They are **reference data, not extractor
goldens**: `TestTwoCharacterReferenceParity` reads them to prove the extraction
preserves every node, attribute, and text value, and never compares bytes or
treats them as expected output.

They document the gap between a native FG export and this tool's output:

- they keep the campaign wrapper `<root version="5.1" dataversion="20260124"
  release="11|CoreRPG:8">`, while the extractor writes `<root version="3.1"
  release="7|CoreRPG:3">`;
- they use CRLF line endings; the extractor normalizes to LF;
- their indentation and blank-line layout differ from the encoder's
  whitespace-preserving output, including the blank placeholders left by the
  filtered `public`/`holder*` tags.

The real goldens are `../expected_character_fistson_4.xml` and
`../expected_character_healman_4.xml`, generated from `../db-2-chars.xml` with
the current extractor and compared byte for byte by
`TestTwoCharacterCampaignMatchesGoldens` and `TestCLIExtractTwoCharacters`.
`TestTwoCharacterReferenceParity` normalizes both sides (whitespace, filtered
`public` tags, injected skill totals, CR/LF, wrapper metadata) and allowlists
the nodes that only the campaign DB stores: the top-level `locked` flag and
Healman's second Shillelagh damage entry with its stored attack modifiers.
