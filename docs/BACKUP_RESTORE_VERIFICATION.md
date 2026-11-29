# Isolated PostgreSQL backup and restore rehearsal

`tests/isolated_backup_restore.py` creates two new synthetic databases in the explicitly named local `referbridge-test-66dffb37952d-db-1` Compose container, applies the application migrations, inserts one synthetic probe row, dumps the source using PostgreSQL custom format, restores it to the other database and checks selected tables and the probe row. It checks the container's Compose project label and port binding and only permits backup output under the D: workspace. It does not connect to the existing `referbridge_test` database or delete the newly created databases or backup.

Run only after confirming that the named container is the disposable test stack:

```powershell
python .\tests\isolated_backup_restore.py --confirm-isolated --output-dir 'D:\Download\ReferBridge_Upgrade_20261127_083839\tools\backup-restore-checks'
```

On 2026-11-29 the command passed using PostgreSQL in the isolated local stack. This validates a minimal synthetic table, not the full application schema, production backup scheduling, encryption, retention, production data recovery, or a deployment rollback. The test deliberately retains its synthetic databases and backup. Backups may contain sensitive data in other contexts; never commit production dumps or credentials to the repository.

## Full migration-chain rehearsal, 2026-11-29

The test was extended to apply the application's migration chain to a newly created synthetic database before backup. A separate newly created database received the restored dump; the check confirmed users, sessions and email_queue tables and the synthetic probe row. The command passed. This proves restoration of the migrated schema and one independent synthetic row, not restoration of representative application records, production database backups, encryption, retention or rollback.

A further rehearsal included a synthetic user, job and linked application. Its first run failed because the fixture omitted required application snapshots; the fixture was corrected and the rerun passed, checking the restored relationship and values. No production data was used.
