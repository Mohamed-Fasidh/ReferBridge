# Account deletion: current data handling

This is a source-level inventory, not a legal retention policy or proof of provider deletion. The application tombstones the account after password and, when enabled, MFA reauthentication. Operations run in one database transaction; private résumé object removal is queued for a separately configured cleanup worker.

| Data | Current handling on deletion |
|---|---|
| Email, password, profile and linked OAuth/MFA credentials | Email and password replaced; profile fields cleared; linked identities, MFA secrets, sessions and reset tokens removed. |
| Applications, interviews, saved jobs and searches | Account-owned application records and their dependent histories are deleted; saved jobs and searches are deleted. |
| Referral requests and sent conversation messages | Outgoing request text is replaced; sent messages are deleted. Referral rows and status history remain for the other participant. Pending and claimed referral emails involving the account are cancelled; mail already accepted by the provider cannot be recalled. |
| Verification evidence | Evidence supplied by the deleted account is replaced; verification request and review history remain. |
| Activity and notifications | Account activity, notifications and notification preferences are deleted. |
| Résumé | Association is removed and object cleanup is queued. Actual file deletion requires an operational worker with the original storage configuration. |
| Job listings and reports | Owned listings are expired but their details remain. Reports and report reasons remain for moderation. These free-text fields can contain personal information. |
| Administrative and security history | Audit and security records can remain linked to the tombstoned user ID; these records must not be described as necessarily anonymous. |
| Backups, provider logs and copies held by other users | Not erased by the account deletion transaction. Actual retention and deletion depend on operator and provider configuration. |

Remaining work: determine and document legally appropriate retention periods and a process for handling requests concerning retained free text, backups and third-party records; verify real storage cleanup and deployed deletion end to end. The table describes current source behavior and does not assert that all retained fields are necessary.
