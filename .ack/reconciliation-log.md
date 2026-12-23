# Reconciliation log

Write an entry at the end of each loop's **Validate** step. Each entry compares *what we said we'd do* against *what actually happened*.

Format:
```
## <date> — <loop / slice>
- Result: pass | pass-with-gaps | fail
- Gaps / drift:
- Decision: loop back | accept | defer to backlog (#issue)
```

---
