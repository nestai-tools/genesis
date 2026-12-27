# Kontrola między dokumentami

[Pełna kontrola](../../knowledge.md) zapisuje `genesis.crosscheck/v1` w `knowledge/crosschecks/<sha>/report.gfb`. Pole `plan` zawiera grupy, dokumenty i zadania, `coverage` liczniki, `answers` wyniki w kolejności zadań, a `addresses` zakresy bajtów cytatów. Pełny tekst bloków pozostaje w źródłach.

[Przebieg z opcjonalnym audytem](../../process.md#opcjonalny-cross-check) przekazuje modelowi grupę artefaktów i kolejne partie bloków dokumentu. [Schemat odpowiedzi](response.schema.json) wymaga listy `findings`. Każda uwaga zawiera UUID, rodzaj, numer bloku, jednoznaczny cytat i notatkę. Nieużywane pola tekstowe mają pustą wartość. Wzmianka wymaga dosłownej nazwy, twierdzenie predykatu i wartości, a relacja predykatu i UUID celu. Model może również wskazać niejednoznaczność lub konflikt.

W trybie `strict` Genesis składa pełną odpowiedź po pokryciu wszystkich bloków. W trybie `adaptive` obowiązuje `plan.selected_windows`. Każdy zakres wskazuje `document_id`, pierwszy i ostatni blok włącznie (`first_block`, `last_block`) oraz listę `artifacts`. Model może używać lokalnych numerów zapisanych jako tekst. Genesis przelicza je na UUID przed zapisem. Raport zachowuje kolejność `jobs` i puste `reviewed_sections` w trybie selektywnym. `coverage` zawiera `selected_artifact_blocks`, `possible_artifact_blocks`, `selected_batches`, `strict_batches` oraz opcjonalne `full_documents`. `plan.index_sha256` oznacza migawkę danych indeksu.

Uwagi pozostają w raporcie. W trakcie `process` z audytem i otwartymi propozycjami niektóre mogą przejść do [weryfikacji uzupełnień](../crosscheck-review/README.md).
