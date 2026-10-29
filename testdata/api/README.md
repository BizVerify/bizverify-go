# API contract fixtures

The JSON files in this directory are copied from the BizVerify API's recorded
contract fixtures: real responses captured from the API, with identifiers and
timestamps normalized. The same files are shared by all BizVerify SDKs.

Do not edit these files by hand. When the API contract changes, replace them
with a fresh copy of the recorded set. Tests should derive expected values from
the files rather than hard-coding them.

The `job-status-*-legacy.json` files are SDK-only: they hold the older
job-status shape (`entityId`, no `job_id`) that the SDK still accepts.
