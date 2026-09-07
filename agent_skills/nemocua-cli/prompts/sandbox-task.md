# Sandbox Task Workflow

Use this workflow when the user wants NeMoCUA to perform work in a computer-use environment.

1. Run `nemocua sandbox list` and `nemocua vm list`.
2. If no suitable sandbox exists, run `nemocua sandbox create`.
3. If the sandbox is not linked, run `nemocua sandbox link <sandbox> <vm>`.
4. Send the task with `nemocua task start <sandbox> --task-id <id> --query "<goal>"`.
5. Watch progress with `nemocua task status <sandbox> --task-id <id>` and `nemocua task logs <sandbox> --task-id <id>`.
6. Use `nemocua sandbox log <sandbox>` for interactive log inspection when needed.
