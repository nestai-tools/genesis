# Kontekst obrazów

[Format zapisu](schema.json) · [Odpowiedź agenta](../media/response.schema.json) · [Skill](../../../skills/genesis-media/SKILL.md)

`genesis.media-context/v1` zapisuje propozycje w `documents/<id>/media/context.json`. `run` dokumentuje [przebieg analizy](../run/README.md), `manifest_sha256` identyfikuje [spis](../media/README.md), a `index_sha256` zabezpiecza podgląd w `context.md`.

Każde wystąpienie ma w `matches` własne `number`. `field` określa źródło dopasowania. `quote` musi być dosłownym fragmentem wskazanego pola tekstowego. `confidence` i `reason` zachowują pewność i uzasadnienie. Przy `field=unresolved` cytat jest pusty i pewność wynosi `low`. Genesis zachowuje w tej kategorii również pozycje bez kontekstu i maski PDF, których nie wysyła do modelu.

Po zmianie źródła lub spisu wcześniejszy wynik pozostaje w historii Git. Sprawdzenie cytatu potwierdza obecność tekstu w danym polu. Trafność dopasowania pozostaje oceną agenta.
