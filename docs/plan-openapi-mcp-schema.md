# Plan: OpenAPI as the source for request constraints and MCP tool schemas

**Status:** implemented locally, not committed
**Rollback:** tag `pre-schema-enforcement` on `50c0245`, the last commit before request-schema enforcement. The live image from that commit is `git-50c024558abe-20261228171914`.

**Goal:** Keep `api/openapi.yaml` as the source of request constraints and of the business-rule prose. The server continues to enforce the formal constraints. `mcpopenapi` publishes each JSON body as one `body` argument whose schema is the OpenAPI body schema, so `tools/list` carries those constraints and descriptions.

Implementation waits until this plan is accepted.

## 1. mcpopenapi

Repository: `/home/yaronf/misc/road-trip-routing/mcpopenapi`.

- Stop flattening JSON body properties into the tool arguments.
- For an `application/json` body, add a `body` property whose schema is the resolved OpenAPI body schema, including `additionalProperties`, `minProperties`, `description`, and nested constraints.
- If the body is required, require `body`.
- On `tools/call`, send `arguments.body` as the HTTP JSON body. Path, query, and header parameters stay top-level arguments.
- Keep the existing `text/plain` `body` string argument.
- Append the body schema description to the tool description when it is present.
- Leave the `Idempotency-Key` behavior as it is: optional in the tool schema, generated when omitted.
- Update the README mapping table and the tests that call `patchTrip` with flat `update_day`.
- Tag a new module version after the tests pass. Tripmap currently pins `v0.3.0`. The local checkout is `main`, nine commits past that tag. The new work starts from current `main`.

This changes the MCP call shape. `patchTrip` fields such as `update_day` and `places` move inside `body`.

## 2. Tripmap OpenAPI prose

Copy the `getSchema` notes into OpenAPI descriptions, on the operation or schema they govern:

- Notes policy and booking policy: API description, `patchTrip`, `PlacePatch`, `PlaceBooking`
- `replaceDayRoutes` guidance: `replaceDayRoutes` and `ReplaceDayRoutesRequest`
- Pin order and the workaround: API description, `getTripYAML`, `DayPatch`, `StopRef`
- Trip settings: `getTrip`, `updateTripSettings`, `TripSettings`
- Itinerary `schema_version` 2: API description

Keep the existing shorter sentences where they already say the same thing, and add the missing detail rather than a second wording.

MCP clients learn constraints and these rules from `tools/list` and the OpenAPI document. Descriptions that currently tell the agent to read `getSchema` must name the operation or schema that now carries the rule.

## 3. Tripmap dependency and checks

- Point tripmap at the new `mcpopenapi` version.
- Keep server-side request validation as it is.
- Keep the in-code checks that depend on stored trip state.
- Update tests that inspect MCP `patchTrip` arguments.
- Keep the HTTP handler and the in-app chat tool for `getSchema`. Set `getSchema` `x-audiences` to `[chat, http]`, so `tools/list` omits it and the HTTP route stays. MCP instructions must stop telling the client to call `getSchema`.
- Validation errors may still name the OpenAPI schema. They must not tell an MCP client to call `getSchema`.
- Run the tripmap tests. Do not commit, push, or deploy until asked.

## 4. Rollback

If the new call shape or the library change fails, return tripmap to `pre-schema-enforcement` or redeploy `git-50c024558abe-20261228171914`.
