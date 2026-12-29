# 0007 Indonesian interface without a language switch

Date: 2026-12-29. Status: accepted. Replaces the PRD proposal "English, i18n ready".

The owner asked for the whole application in informal Indonesian. Texts are written directly in the code, in Indonesian, with "kamu". There are no translation keys, because there is one language.

- Terms that database users know in English stay: query, index, primary key, commit, rollback, export, import.
- Code never decides by the text of a message. It uses the codes in `internal/domain` and the state names in `bindings/api.ts`; `frontend/src/app/words.ts` turns states into words.
- Messages of a database server are shown unchanged.
- Logs, code and developer documents stay English.
- Numbers, dates and times use the `id-ID` notation.
