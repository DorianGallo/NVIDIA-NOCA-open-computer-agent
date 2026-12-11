# Sandbox Task Workflow

Use this workflow when the user wants NOCA to perform work in a computer-use environment.

1. Run `noca sandbox list` and `noca vm list`.
2. If no suitable sandbox exists, run `noca sandbox create`.
3. If the sandbox is not linked, run `noca sandbox link <sandbox> <vm>`.
4. Send the task with `noca task start <sandbox> --task-id <id> --query "<goal>"`.
5. Watch progress with `noca task status <sandbox> --task-id <id>` and `noca task logs <sandbox> --task-id <id>`.
6. Use `noca sandbox log <sandbox>` for interactive log inspection when needed.
