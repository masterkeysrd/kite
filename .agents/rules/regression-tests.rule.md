---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: regression-tests
  description: Header format for regression test files
spec:
  triggers:
    globs:
      - "tests/regressions/**"
    useWhen: Adding or editing a regression test
---
Every file in `tests/regressions/` starts with a package comment naming the covered component
and the originating task or bug:

```go
// Regression tests for <ComponentName> — covers <TSK-XXX / brief description>.
```
