# A landed record names its form and the versions it was answered against (ISS-307)

A form that declares `lands_in` writes one record to its host's record writer on every send. Until now that record carried the key parts, the mapped answers and nothing about which form or which wording of each question they came from. The form id appeared only when `keyed_by` happened to name `form`, and no question's version appeared anywhere. A host that stores the record could not say later which questions a stored value had answered once a question had been versioned.

This page adds two neutral fields to the landed record so the host can keep that. Hub decisions D-82 and D-93 are the reason: a record keeps the form and the question versions it was done against, so editing a question later never changes what an old record means.

## The new fields

`models.LandedRecord` gains two fields beside `record`, `key` and `fields`:

| Field | JSON | Holds |
| --- | --- | --- |
| `FormID` | `form_id` | The id of the form the send was made on. |
| `Questions` | `questions` | One entry per question answered in the send, ordered by `field`. |

Each entry of `Questions` is a `models.LandedQuestion`:

| Field | JSON | Holds |
| --- | --- | --- |
| `Field` | `field` | The landed field the answer went to, the value `lands_in.field_map` gives for that question. |
| `QuestionID` | `question_id` | The id of the question the answer names. |
| `Version` | `version` | That question's `version`, counting from one. |

`field` is there so a host can pair a version with the value in `fields` without a second lookup. Two questions mapped to one field are one entry in `fields` already (the later answer wins), and `questions` keeps the same rule, so a field appears once in each.

The key parts are unchanged. `form_id` is not a key part and `keyed_by` still decides the key; a form that keys itself by `form` keeps doing so, and the key and `form_id` then agree.

## How a question's version is read

A question row has `version` (1 for a question as first added) and `supersedes_question_id` (empty for the first version). Versioning a question adds a new row with `version` one higher and leaves the earlier row in place; only the newest row of a chain is current, and an earlier row is never rewritten.

A send names each answer's question by id. The landed entry reads `version` off the question row that id names, at the moment of the send. It does not look the chain up and does not substitute the current version.

## A question superseded since the answer

- **A question superseded before the send, answered by id.** The answer still names the earlier row, so the entry carries the earlier version. The record says the answer was given to the wording it was given to.
- **A question superseded after the send.** Nothing happens to the landed record. The module lands at the moment of the send and never rewrites a record it has written; the entry keeps the version it had. The host that stored it keeps it as it stands.
- **A resend after the supersession.** A resend lands a new record. Its entries carry the versions of the questions that resend names, so a resend that names the new row reads the new version, and the host's own rule for a second write under one key (replace, or append) decides what happens to the first.
- **A question stored before versions were counted** reads version 0 and lands as 0. No row written by this module is in that state; `AddQuestion` has always set 1.

## A form with no landing

`land` returns before anything is built when the form declares no `lands_in`, so no record is composed and no writer is asked. A form with no landing is unchanged: the new fields exist only on a record that was going to be written anyway.

## What stays the same on a form that lands

`record`, `key` and `fields` are built exactly as before, from the same context and the same field map, and every refusal (unmapped question, key part with no value, writer failure) is unchanged. A test that reads those three fields passes as it was; the only difference is `form_id` and `questions` appearing on the record.

`LandsIn.Land` takes the form id from the `form` entry of its context map, which `sentAnswers.context` already supplies, so its signature does not change. A caller that passes no `form` entry gets an empty `form_id`.

## What this module does not do

- It does not store the new fields anywhere: the record writer is the host's, and the host decides where in the stored document they sit. The hub's catalog writer is ISS-303 TD-7880.
- It does not change how forms stores its own answers. The answer rows, the submission row and the question rows are as they were, and `forms.blueprint.json` has no change, because a landed record is a value passed to the writer and not a declared object.

Tests: `landed_versions_test.go` and `models/lands_in_versions_test.go`.
