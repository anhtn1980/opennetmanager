# Next Actions

**Current state: paused pending owner research and review.**

## Next session — review first
1. Re-read the project charter and all architecture documents.
2. Confirm product scope, target deployment model and M0/M1 boundaries.
3. Review the logical data model, API draft and plugin architecture for gaps.
4. Compare runtime/framework, database, queue/scheduler and plugin isolation options.
5. Review security, authentication, authorization and secret-management requirements.
6. Decide the license and contribution model.
7. Record accepted decisions as ADRs and update the decision log.
8. Agree M1 acceptance criteria and create prioritized GitHub issues.

## After owner approval only
9. Scaffold the application and CI.
10. Add configuration, logging and health endpoint.
11. Add domain model and database migrations with tests.
12. Implement authenticated read-only API skeleton.

Do not start steps 9–12 until the owner has reviewed the design and explicitly approved implementation.
