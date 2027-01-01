# thp CLI ↔ thehappyprogrammer.com API

What the `thp` CLI calls. Every `/api/cli/*` endpoint takes `Authorization: Bearer <token>`
(the token from the device login) and returns JSON. The token works on `/api/cli/*` only: there is
no `bearer()` plugin, so a leaked CLI token can't act on the rest of the site.

The CLI sends `User-Agent: thp-cli/<version> (<os>)`. The site labels CLI sessions in Settings by the
`thp-cli/` prefix, so keep the format. An account keeps at most 3 CLI sessions: a new login signs the oldest out.

The shapes reuse the website's own types where they exist: `RunResult` and `TestResult` from
`app/(workspace)/types.ts`, and `RankUpToast` from `lib/notifications/types.ts`.

## Login and account

| Method | Path | Used by |
|---|---|---|
| POST | `/api/auth/device/code` | `thp login`: Better Auth's `deviceAuthorization()`, client `thp-cli`, 10 min expiry, 5 s interval |
| POST | `/api/auth/device/token` | `thp login` |
| GET | `/api/cli/me` | `thp whoami` and the name shown after login: `{ name, username, email, isPro }` |
| POST | `/api/cli/logout` | `thp logout`: 204, revokes the session. The CLI deletes its token either way. |

## Errors (all `/api/cli/*` endpoints)

Non-2xx responses carry `{ "error": "Human readable message", "code"?: "…" }`. The CLI prints `error`.

| Status | When | `code` |
|---|---|---|
| 400 | Bad body or query, or the problem has no starter code in that language | `invalid` |
| 401 | No token, or the session expired or was revoked | |
| 403 | The problem needs Pro | `pro_required` (the CLI links to /pricing) |
| 404 | No problem with that slug | `not_found` |
| 503 | Judge0 unavailable, or the problem can't be judged yet | `judge_unavailable` |

## Shared shapes

```ts
type Language = "python" | "javascript" | "typescript" | "go" | "rust" | "swift" | "java" | "cpp" | "c";
type Kind = "algo" | "bug-hunt";
type Difficulty = "easy" | "medium" | "hard";
type Status = "todo" | "attempted" | "solved";   // user_problem_progress.status, todo if no row

type ProblemSummary = {
  slug: string;
  kind: Kind;
  title: string;
  difficulty: Difficulty;
  category: string;          // problems.category, e.g. "Arrays"
  tags: string[];            // tag labels
  isFree: boolean;
  locked: boolean;           // needs Pro and the user doesn't have it
  status: Status;            // this user's
  xp: number;                // what a first accepted solve pays right now (after hints; 0 once solved)
  isDaily: boolean;          // today's daily challenge for this user's track (free or pro)
};

type CliProblem = ProblemSummary & {
  url: string;               // absolute, e.g. https://thehappyprogrammer.com/algorithms/two-sum
  description: string;       // markdown
  language: Language;        // the one asked for
  languages: Language[];     // every language with starter code
  starterCode: string;       // starter code in `language` (for a bug hunt: the broken code)
  sampleTests: { id: number; input: string; expectedOutput: string; explanation?: string }[];
  hintCount: number;
  hintsRevealed: string[];   // the hints this user already opened, in order
  xpAfterNextHint: number;   // what `xp` becomes if they open one more hint
  progress: {
    attempts: number;
    xpEarned: number;
  };
  /** The user's most recent submission IN `language`, or null. Powers "start from your last attempt". */
  lastAttempt: {
    code: string;
    status: string;          // submission_status, e.g. "wrong_answer"
    passed: number;          // from submissions.test_results
    total: number;
    createdAt: string;       // ISO
  } | null;
};
```

## Endpoints

### 1. List problems

`GET /api/cli/problems?kind=algo&difficulty=easy&status=todo&topic=arrays&lang=go&cursor=…`

Every query parameter is optional. `lang` keeps problems with starter code in that language.
`topic` matches the category or a tag name. Returns published problems only.

```json
{ "problems": [ProblemSummary], "nextCursor": "opaque-string-or-null" }
```

Page size around 50.

### 2. Pick one for me (`thp next`)

`GET /api/cli/problems/next?lang=go&kind=algo&difficulty=easy&status=todo&topic=arrays&exclude=two-sum,valid-parentheses`

- `lang` is required. `status` defaults to `todo`.
- `status=todo` means never touched, `attempted` means tried but not solved, and `solved` is for a redo.
- Only problems the user can open (free, or they have Pro), that are judgeable (`judge` not null)
  and have starter code in `lang`.
- `exclude` is a comma-separated list of slugs the CLI picked recently, so you don't get the same one twice.
- **Daily first:** if today's daily challenge for the user's track matches every filter, the user
  hasn't solved it, and it isn't in `exclude`, return it (with `isDaily: true`). Otherwise random
  among matches. Since the CLI puts what it picked into `exclude` next time, running `thp next`
  again moves on to a random one.

```json
{ "problem": CliProblem }      // or { "problem": null } when nothing matches (200, not 404)
```

### 3. Get one problem (`thp pull <slug>`)

`GET /api/cli/problems/:slug?lang=go`

`lang` is required. Returns `CliProblem` (not wrapped). 400 `invalid` if there's no starter code in `lang`.

### 4. Run the sample tests (`thp test`)

`POST /api/cli/problems/:slug/run`, body `{ "language": "go", "code": "…" }`

Same as the workspace's `runCode` with `mode: "run"`. Returns the `RunResult` as is:

```json
{ "mode": "run", "status": "wrong_answer", "runtime": 4, "memoryUsage": 1200,
  "passed": 2, "total": 3, "results": [TestResult], "error": "…", "stdout": "…", "stderr": "…" }
```

### 5. Submit (`thp submit`)

`POST /api/cli/problems/:slug/submit`, body `{ "language": "go", "code": "…" }`

Same as `runCode` with `mode: "submit"`: it records the submission, counters and XP.

```json
{
  "result": RunResult,
  "xpAwarded": 10,          // XP this submit earned (0 for a failed submit or a re-solve)
  "firstSolve": true,       // false when they had already solved it (a "redo")
  "rankUp": { "title": "…", "body": "…" }   // RankUpToast, or null
}
```

The CLI prints "+N XP" when `xpAwarded > 0` and "Solved again" when accepted with `firstSolve: false`.
Re-solving an already-solved problem pays no XP, as on the website: `xpAwarded: 0, firstSolve: false`.

**`Idempotency-Key` header.** Each `thp submit` sends a new random UUID v4 in `Idempotency-Key`
(1–255 visible ASCII characters, scoped to the user; optional on the server for now). The CLI
sends the same key again only when that one submit retries: after a network error or timeout, a
502 or 504, or a 409. It makes at most 4 attempts, waiting 1, 2 and 4 seconds between them, and
never reuses a key across runs, since an edited solution would then get a 422. The server
(mitionjs `idempotency()`, after auth, the rate limit and the in-flight limit) answers:

| Case | Answer |
|---|---|
| First request with a key | Judged and recorded as usual |
| Same key, same body, first one finished | The stored status and body again, with `Idempotent-Replayed: true`. Nothing is recorded twice, so `xpAwarded` and `firstSolve` are the first answer's. 403 and 404 are stored and replayed too; 5xx and 429 are not, so a retry after those runs again. |
| Same key while the first is still judging | 409 `{ "error": "A request with this Idempotency-Key is still running" }` |
| Same key, different body | 422 `{ "error": "This Idempotency-Key was used for a different request" }` |
| Malformed key | 400 `{ "error": "Idempotency-Key must be 1 to 255 visible ASCII characters" }` |

If the last attempt still gets 409, the CLI says the submit is still being judged and points to
the problem's page on the website. Other errors print `error` as usual.

### 6. Reveal the next hint (`thp hint`)

`POST /api/cli/problems/:slug/hints`, body `{ "index": 1 }`

`index` is the 0-based hint to open: the CLI sends `hintsRevealed.length` from endpoint 3, so a
repeated request can't open two. Same as `revealNextHint`.

```json
{ "index": 1, "hint": "markdown", "xp": 5 }   // xp: what a solve pays now
```

### 7. Today's daily challenge (`thp daily`)

`GET /api/cli/daily?lang=go`

`lang` is required. The daily for the user's track: the same row of `daily_challenges` the
website shows them (pick it if the day has none yet, as `/feed` does).

```json
{
  "day": "2026-12-29",              // UTC
  "solved": false,                  // the user solved today's daily
  "streak": 4,                      // current daily streak in days; today counts once it is solved
  "slug": "valid-anagram",
  "title": "Valid Anagram",
  "languages": ["go", "python"],    // languages with starter code
  "problem": CliProblem             // null when there's no starter code in `lang`
}
```

Answer 200 even when `problem` is null, so the CLI can say which languages it is in.

## Notes for the implementation

- `runCode` and `revealNextHint` read the session from cookies and call `refresh()`, which only works in
  server actions: move the core into a function both the action and the route handler call, with the
  `/api/cli/*` handlers resolving the user from the Bearer token themselves.
- Slugs are unique across kinds, so `/api/cli/problems/:slug` can look up the kind (and the
  algo or bug-hunt store) from the `problems` row.

## Later (not built in the CLI yet)

- `GET /api/cli/stats`: XP, rank, streak, solved counts by difficulty and language (`thp me`).
- `GET /api/cli/feed`: today's bug hunt and puzzle, and quests.
