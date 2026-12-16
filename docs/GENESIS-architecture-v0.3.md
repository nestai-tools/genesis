---
title: "Genesis — Programmable Knowledge Framework"
author: "Bartek Blicharski"
contact: "bartek5186@gmail.com"
version: "0.3.0-draft"
status: "RFC / dokument do dyskusji"
date: "2026-12-13"
architecture: "VKPA — Versioned Knowledge Projection Architecture (nazwa robocza)"
---

# Genesis

## Programmable Knowledge Framework

> Knowledge is programmable.
>
> One knowledge base. Multiple perspectives. Traceable origins.

**Autor koncepcji:** Bartek Blicharski  
**Wersja:** 0.3.0-draft  
**Status:** robocza specyfikacja architektury do przeglądu, komentowania i dalszego rozwijania.

Genesis jest koncepcją frameworka do budowania, wersjonowania, przetwarzania oraz programowania projekcji wiedzy, przeznaczonego dla ludzi, aplikacji i systemów sztucznej inteligencji. Nazwa Genesis odnosi się do genezy wiedzy; sowa jest proponowanym symbolem projektu.

Dokument rozwija założenia przedstawione przez autora w rozmowie z AI. Nie opisuje istniejącej implementacji. Nazwy komponentów, formaty danych, kontrakty, komendy i wartości wydajności są propozycjami projektowymi, o ile nie zaznaczono inaczej.

### Jak czytać i komentować dokument

- **Założenie** — element wynikający bezpośrednio z koncepcji autora.
- **Propozycja** — rozwinięcie architektoniczne wymagające akceptacji.
- **Otwarte** — kwestia nierozstrzygnięta.
- Identyfikatory `G-01`, `D-01`, `Q-01` i `MVP-01` ułatwiają odnoszenie się do konkretnych punktów.
- Komentarze można dopisywać bezpośrednio w Markdown, np. `> [Bartek] D-03: ...`.

### Zmiany w wersji 0.3.0-draft

Wersja rozwija cztery kolejne założenia autora: lokalną nawigowalną projekcję Markdown, jawny koszt tokenowy zasobów, doskonalenie wiedzy podczas jej konsumpcji oraz ochronę przed regresją modeli i cyklicznymi zmianami treści. Dodano także natywny mechanizm podłączania istniejących modeli decyzyjnych (System One), np. `basal` Remigiusza Kinasa, do funkcji systemowych. Genesis nie zakłada trenowania własnego modelu guarda.

Najważniejsze rozszerzenia: [9.9–9.11](#99-enhanced-document-projection-edp) (EDP, tokeny, reprezentacje wielorozdzielcze), [14.4](#144-continuous-knowledge-refinement) (pętla odkrywania), [15.4–15.8](#154-model-registry-i-quality-watermark) (Evolution Guard, historia, modele systemowe) oraz [16.3](#163-rozszerzenie-obu-scenariuszy-nawigacja-i-ewolucja). Zaktualizowano cele, strukturę repozytorium, konfigurację, wydajność, testy, MVP i pytania otwarte. Wszystkie przykłady techniczne i biblijne z v0.2 zachowano.

**Założenia autora:** słabszy ani równorzędny jakościowo model nie może samodzielnie modyfikować zaakceptowanej treści; istotne poprawki muszą uwzględniać historię wcześniejszych zmian; lokalna projekcja ma być użyteczna dla AI bez serwera bazodanowego; system może korzystać z modeli decyzyjnych. Konkretne kontrakty, progi, nazwy komponentów, polityki wyjątków i metryki w tym dokumencie pozostają propozycjami do zatwierdzenia. Żaden benchmark Genesis nie został wykonany.

### Zmiany w wersji 0.2.0-draft

Zachowano przykład techniczny i dodano drugi, równoległy przypadek użycia: analizę całej Biblii jako wieloksięgowego korpusu tekstowego. Rozszerzenia znajdują się przy modelu wiedzy, czasie, ekstrakcji, delcie, SDK, runtime, CLI, benchmarkach i pracy agentów oraz w pełnym scenariuszu 16.2. Celem jest sprawdzenie, czy Genesis rzeczywiście pozostaje niezależny od dziedziny.

Przykład biblijny jest projektem demonstracyjnym, nie wynikiem wykonanej analizy korpusu. Odwołania do ksiąg, rozdziałów i wersetów są ilustracyjnymi punktami odniesienia; przed implementacją należy je zweryfikować względem konkretnego wydania i jego numeracji. Identyfikatory, dane wykonawcze, schematy oraz komendy są przykładowe. Nie przyjmuje się żadnego stanowiska w kwestii historyczności, teologii ani prawdziwości religijnej opisywanych zdarzeń.

## Spis treści

1. [Wizja i problem](#1-wizja-i-problem)
2. [Zasady fundamentalne](#2-zasady-fundamentalne)
3. [Architektura ogólna](#3-architektura-ogólna)
4. [Repozytorium i struktura projektu](#4-repozytorium-i-struktura-projektu)
5. [Model wiedzy](#5-model-wiedzy)
6. [Czas, wersje i gałęzie](#6-czas-wersje-i-gałęzie)
7. [Proces pozyskiwania wiedzy](#7-proces-pozyskiwania-wiedzy)
8. [Knowledge Delta](#8-knowledge-delta)
9. [Framework programowania projekcji](#9-framework-programowania-projekcji)
    - [9.9. Enhanced Document Projection](#99-enhanced-document-projection-edp)
    - [9.10. Token Awareness](#910-token-awareness-i-context-budget-manager)
    - [9.11. Multi-Resolution Knowledge](#911-multi-resolution-knowledge-representation)
10. [Runtime, zależności i kompilacja przyrostowa](#10-runtime-zależności-i-kompilacja-przyrostowa)
11. [Migracje i spójność](#11-migracje-i-spójność)
12. [CLI i konfiguracja](#12-cli-i-konfiguracja)
13. [Wydajność i skalowanie](#13-wydajność-i-skalowanie)
14. [Współpraca z AI i agentami](#14-współpraca-z-ai-i-agentami)
    - [14.4. Continuous Knowledge Refinement](#144-continuous-knowledge-refinement)
15. [Bezpieczeństwo, walidacja i obserwowalność](#15-bezpieczeństwo-walidacja-i-obserwowalność)
    - [15.4. Model Registry i Quality Watermark](#154-model-registry-i-quality-watermark)
    - [15.5. Knowledge Evolution Guard](#155-knowledge-evolution-guard--jev-nazwa-robocza-do-potwierdzenia)
    - [15.6. Stabilizacja i limity](#156-stabilizacja-limity-i-zakończenie-ewolucji)
    - [15.7. System Models i Decision Engine](#157-system-models-i-decision-engine-system-one)
    - [15.8. Granice bezpieczeństwa guarda i testy](#158-granice-bezpieczeństwa-guarda-i-testy)
16. [Przykłady end-to-end](#16-przykłady-end-to-end)
    - [A. Dokumentacja techniczna](#161-przykład-a-dokumentacja-techniczna)
    - [B. Analiza całej Biblii](#162-przykład-b-analiza-całej-biblii)
    - [16.3. Nawigacja i ewolucja w obu domenach](#163-rozszerzenie-obu-scenariuszy-nawigacja-i-ewolucja)
17. [Implementacja i MVP](#17-implementacja-i-mvp)
18. [Inspiracje i pozycjonowanie](#18-inspiracje-i-pozycjonowanie)
19. [Decyzje i pytania otwarte](#19-decyzje-i-pytania-otwarte)
20. [Manifest](#20-manifest)

---

## 1. Wizja i problem

Klasyczne systemy pracy z dokumentami przechowują przede wszystkim dokumenty. Systemy RAG dodają mechanizm wyszukiwania fragmentów i przekazywania ich modelowi językowemu. Grafy wiedzy dodają reprezentację encji oraz relacji. Żadne z tych rozwiązań rozpatrywane osobno nie stanowi jednak kompletnego frameworka do programowania reprezentacji wiedzy.

Rozważmy dokument PDF liczący 1000 stron. Dokument zawiera wymagania, osoby, miejsca, decyzje, zdarzenia, daty, tabele, ilustracje i wzajemnie zależne informacje. To samo wymaganie może występować na wielu stronach, przyjmować różne formy i zmieniać się w czasie. Kolejny dokument może je potwierdzać, rozszerzać albo podważać.

Genesis ma przekształcać taki materiał w trwałą, identyfikowalną i wersjonowaną reprezentację wiedzy, zachowując możliwość powrotu do źródeł. Następnie ma pozwalać programiście definiować dowolne użyteczne projekcje tej wiedzy.

### 1.1. Cele

| ID | Cel |
|---|---|
| G-01 | Zachowanie dokumentów źródłowych i ich adresowalnych fragmentów. |
| G-02 | Ekstrakcja artefaktów, wystąpień, twierdzeń, relacji i zdarzeń. |
| G-03 | Identyfikacja artefaktów niezależnie od dokumentów, w których występują. |
| G-04 | Zachowanie historii zmian, chronologii i pochodzenia informacji. |
| G-05 | Plikowe, lokalne repozytorium wiedzy wersjonowane przy użyciu Git. |
| G-06 | Programowalne, wymienne i komponowalne projekcje. |
| G-07 | Przyrostowa analiza nowych dokumentów z uwzględnieniem istniejącej wiedzy. |
| G-08 | Odtwarzanie projekcji bez ponownej ekstrakcji przez LLM. |
| G-09 | Niezależność od konkretnego modelu AI i silnika bazy danych. |
| G-10 | Audytowalność odpowiedzi, wniosków oraz transformacji wiedzy. |
| G-11 | Lokalna, nawigowalna projekcja Markdown dostępna bez serwera i bez zainstalowanego Genesis po jej wygenerowaniu. |
| G-12 | Jawny, wersjonowany koszt tokenowy zasobów i kontekstu. |
| G-13 | Ciągłe doskonalenie wiedzy i indeksów podczas ich używania, również bez nowych źródeł. |
| G-14 | Ochrona zaakceptowanych zasobów przed regresją, oscylacją i bezwartościowymi zmianami. |
| G-15 | Wymienne modele decyzyjne, generatywne i deterministyczne mechanizmy systemowe. |

### 1.2. Czego Genesis nie ma być

Genesis nie jest kolejnym produktem typu chatbot, wyłącznie bazą wektorową, wyłącznie grafem wiedzy ani zamiennikiem dla modelu językowego. RAG jest sposobem pobierania kontekstu i konsumpcji jednej lub kilku projekcji, a nie rdzeniem frameworka.

Nie zakłada się też, że wszystkie informacje zapisane w repozytorium są prawdziwe. Repozytorium jest kanonicznym zapisem tego, co system pozyskał, przyjął, zakwestionował lub wywnioskował. Wiarygodność twierdzeń jest odrębnym problemem.

## 2. Zasady fundamentalne

**Założenia:** dokument jest materiałem źródłowym; artefakty są trwałymi jednostkami wiedzy; Git zachowuje ich historię; grafy, indeksy i inne reprezentacje są projekcjami.

**Proponowane reguły architektury:**

1. Knowledge as Code — wiedza i jej definicje są przechowywane w postaci możliwej do wersjonowania, przeglądu, porównania i walidacji.
2. Source-first — każde twierdzenie oparte na dokumencie musi posiadać referencję do materiału źródłowego.
3. Identity-first — artefakt ma stabilną tożsamość; jego nazwa, stan i wystąpienia mogą się zmieniać.
4. Projection-first — żadna baza odczytowa nie narzuca kanonicznego modelu wiedzy.
5. Incremental-first — domyślną strategią jest analiza i przetwarzanie zmian, a nie pełny rebuild.
6. Temporal awareness — czas zdarzenia, obowiązywania i pozyskania informacji są odrębnymi wymiarami.
7. Explicit uncertainty — system przechowuje sprzeczności, hipotezy i brak pewności zamiast wymuszać pozornie jednoznaczną odpowiedź.
8. Reproducibility — projekcja identyfikuje wersję wejścia, definicji, konfiguracji i zależności.
9. Controlled writes — wynik projekcji nie staje się automatycznie kanoniczną wiedzą.
10. Filesystem-first — lokalna projekcja jest podstawowym interfejsem pracy z wiedzą; bazy są opcjonalnymi akceleratorami.
11. Token awareness — przed odczytem agent może oszacować koszt fragmentu, artefaktu lub całej hierarchii.
12. Progressive disclosure — nawigacja odsłania kolejne poziomy szczegółowości na żądanie, nie kosztem pomijania dowodów.
13. Continuous refinement — używanie wiedzy może generować propozycje jej udoskonalenia; źródło pozostaje niezmienne.
14. Quality monotonicity — domyślnie wymagania jakościowe dla automatycznego zapisu nie maleją; lepszy model to warunek konieczny, nie wystarczający.
15. Stability — zmiana musi wnosić mierzalną wartość, uwzględniać historię i nie powodować oscylacji.
16. Decision-first, generation-on-demand — decyzje proste są rozstrzygane przez kod lub wyspecjalizowane modele, LLM włączany jest w razie potrzeby.

## 3. Architektura ogólna

```mermaid
flowchart TD
    S[Dokumenty źródłowe] --> I[Ingestion Engine]
    I --> A[Knowledge Analyzer]
    P[Opublikowane projekcje] -->|Kontekst i kandydaci| A
    A --> C[Entity Resolution i walidacja]
    C --> D[Knowledge Delta]
    D --> K[Kanoniczne repozytorium Git]
    K --> B[Projection Planner]
    B --> R[Projection Runtime]
    R --> P
    R --> V[Projekcje tymczasowe]
    P --> Q[Knowledge Query API]
    V --> Q
    Q --> L[LLM / Agenci / Aplikacje]
    L -->|Propozycje zmian| C
```

W diagramie pętla od projekcji do analizy nie oznacza cyklu kompilacji: analiza nowego dokumentu korzysta z ostatniego spójnego snapshotu wiedzy oraz z własnego, tymczasowego indeksu bieżącej ekstrakcji. Projekcje docelowe powstają dopiero po ustaleniu nowego snapshotu.

### 3.1. Komponenty

| Komponent | Odpowiedzialność |
|---|---|
| Genesis CLI | Inicjalizacja workspace, import, plan, analiza, build, diagnostyka. |
| Ingestion Engine | Konwersja dokumentów, strony, bloki, grafiki, tabele, identyfikatory źródeł. |
| Knowledge Analyzer | Wyspecjalizowane analizatory AI i reguły deterministyczne. |
| Knowledge Core | Artefakty, twierdzenia, wystąpienia, ontologie, relacje i kontrakty danych. |
| Knowledge Repository | Odczyt i zapis kanonicznej wiedzy, Git, snapshoty i delty. |
| Projection SDK | Definiowanie, testowanie i komponowanie projekcji. |
| Projection Planner | Graf zależności, identyfikacja wpływu zmian i plan wykonania. |
| Projection Runtime | Scheduler, cache, workery, checkpointy, materializacja i publikacja. |
| Knowledge Query API | Jednolity dostęp do projekcji, źródeł oraz stanów wiedzy. |
| Governance | Walidacja, polityki akceptacji, uprawnienia, audyt i pochodzenie. |

**Propozycja:** oddzielić cykl kompilacji dokumentów do kanonicznej wiedzy od cyklu kompilacji wiedzy do projekcji. Można je uruchomić jedną komendą CLI, ale powinny mieć odrębne kontrakty oraz punkty wznowienia.

### 3.2. Płaszczyzny systemu i lokalny profil działania

| Płaszczyzna | Składniki |
|---|---|
| Knowledge Plane | Źródła, artefakty, twierdzenia, dowody, historia, SDK projekcji. |
| Intelligence Plane | Analizatory, modele generatywne i decyzyjne, Context Navigator, routing. |
| Governance Plane | Model Registry, polityki zapisu, Evolution Guard, walidacja i audyt. |

```mermaid
flowchart LR
    S[Źródła] --> N[Normalize]
    N --> B[Indeks bazowy]
    B --> A[Analyze]
    K[Snapshot wiedzy] --> A
    A --> D[Propozycja delty]
    D --> G[Evolution Guard]
    G -->|Akceptacja| K2[Nowy snapshot]
    K2 --> P[Projection Runtime]
    P --> E[EDP Markdown]
    P --> X[Opcjonalne projekcje DB]
    E --> C[Context Navigator]
    X --> C
    C --> L[Agent]
    L -->|Odkrycie| D
    G -->|Odrzucenie / review| H[Rejestr decyzji]
    H --> G
    M[Model Registry i polityki] --> G
```

Pętla sprzężenia zwrotnego jest pętlą kolejnych transakcji, nie cyklem zależności w pojedynczym DAG builda. Agent czyta opublikowany snapshot, a zapis jest propozycją do przyszłej generacji.

**Genesis Local:** pliki Markdown/JSON, Git, lokalny katalog zasobów, EDP, nawigacja i opcjonalnie wbudowany indeks SQLite/FTS. Czytanie gotowej projekcji nie wymaga uruchamiania Genesis, LLM serwerowego ani zewnętrznej bazy. Analiza i przyjmowanie zmian wymagają właściwych narzędzi wykonawczych oraz modelu, jeśli zadanie tego potrzebuje.

**Genesis Extended:** ten sam Core, rozszerzony o adaptery PostgreSQL, Neo4j, pgvector, PostGIS, API i rozproszone workery. Nie jest to osobny produkt ani odmienny model wiedzy. Kontrakty, identyfikatory i polityki pozostają wspólne.

## 4. Repozytorium i struktura projektu

Workspace jest katalogiem zawierającym `genesis.init.json`. Może reprezentować pojedynczy projekt, organizację, sprawę, bibliotekę dokumentów lub inną domenę wiedzy.

```text
genesis-workspace/
├── genesis.init.json
├── .git/
├── .gitignore
├── sources/
│   └── DOC-001/
│       ├── index.md
│       ├── metadata.json
│       ├── original.ref.json
│       └── pages/
│           ├── 0001/
│           │   ├── content.md
│           │   ├── blocks.json
│           │   ├── images/
│           │   └── tables/
│           └── 0002/
│               └── content.md
├── knowledge/
│   ├── artifacts/
│   │   ├── requirements/
│   │   ├── persons/
│   │   ├── events/
│   │   └── locations/
│   ├── mentions/
│   ├── assertions/
│   ├── relations/
│   ├── evidence/
│   └── changes/
├── schemas/
├── ontologies/
├── analyzers/
├── projections/
│   ├── graph/
│   ├── temporal/
│   ├── semantic/
│   └── custom/
├── migrations/
├── tests/
└── .genesis/
    ├── cache/
    ├── staging/
    ├── checkpoints/
    ├── dependency-index/
    ├── builds/
    ├── locks/
    └── metrics/
```

### 4.1. Granice przechowywania

| Dane | Lokalizacja | Status |
|---|---|---|
| Oryginały dokumentów i grafik | Git lub magazyn obiektowy adresowany hashem | Trwałe źródło |
| Strony, bloki i indeks dokumentu | `sources/` | Trwałe, adresowalne dane |
| Artefakty i twierdzenia | `knowledge/` | Kanoniczna wiedza |
| Ontologie i definicje analizatorów | `ontologies/`, `analyzers/` | Wersjonowane |
| Definicje projekcji i migracji | `projections/`, `migrations/` | Wersjonowane |
| Wyniki zaakceptowanej ekstrakcji AI | Repozytorium lub trwały magazyn wskazany manifestem | Trwałe |
| Indeksy, cache i checkpointy | `.genesis/`, zewnętrzne silniki | Odtwarzalne lub operacyjne |

Pliki duże i binarne nie muszą znajdować się bezpośrednio w historii Git. Mogą być przechowywane przez Git LFS lub w magazynie obiektowym, pod warunkiem zachowania hasha, referencji, uprawnień i dostępności dla historycznych snapshotów. Sam hash nie wystarczy do odtworzenia utraconego pliku.

**Otwarte:** czy miliony artefaktów pozostaną pojedynczymi plikami, czy zostaną wprowadzone shardy (np. według prefiksu identyfikatora), pliki JSONL lub pakiety obiektów. Interfejs repozytorium powinien ukrywać ten szczegół przed SDK projekcji.

### 4.2. Strona jako jednostka adresowania, niekoniecznie analizy

Strona jest dobrym miejscem przechowywania oraz cytowania materiału PDF. Nie musi być najlepszą jednostką semantyczną. Akapit, tabela lub wymaganie mogą przechodzić przez granicę stron. Genesis powinien zachować mapowanie dokument → strona → blok → zakres tekstu / współrzędne, a analizatory powinny móc grupować sąsiednie bloki i sekcje.

**Przykład B — korpus biblijny.** W przypadku Biblii obok fizycznych stron warto zachować logiczne adresy: wydanie → księga → rozdział → werset → zakres znaków. Jedna księga może być osobnym dokumentem logicznym, nawet gdy całe wydanie dostarczono w jednym PDF. Alternatywnie całe wydanie może być dokumentem, a księgi jego sekcjami. W obu wariantach adres źródłowy musi być stabilny i rozróżniać wydania.

```text
bible-workspace/
├── genesis.init.json
├── sources/
│   └── BIB-ED-A/
│       ├── index.md
│       ├── metadata.json
│       ├── original.ref.json
│       ├── pages/                  # jeśli źródło ma fizyczne strony
│       └── books/
│           ├── GEN/               # Księga Rodzaju
│           │   ├── index.md
│           │   └── chapters/017/
│           │       ├── content.md
│           │       └── blocks.json # wersety i mapowanie na strony
│           ├── MAT/               # Ewangelia Mateusza
│           └── LUK/               # Ewangelia Łukasza
├── knowledge/
│   ├── artifacts/{persons,locations,events,themes}/
│   ├── mentions/
│   ├── assertions/
│   └── evidence/
├── ontologies/biblical-corpus.v1.json
├── analyzers/
└── projections/{genealogy,narrative-timeline,journeys,theme-occurrences}/
```

Ścieżki z nawiasami klamrowymi oznaczają grupy katalogów. Jeżeli `content.md` powiela tekst stron, jest to reprezentacja znormalizowana powiązana z oryginałem, a nie niezależne źródło. Licencję tekstu i możliwość przekazywania go modelom należy ustalić osobno.

### 4.3. Rozszerzenia repozytorium w v0.3

```text
genesis-workspace/
├── genesis.init.json
├── sources/                       # źródło, indeks strukturalny i bloki
├── knowledge/
│   ├── artifacts/
│   ├── assertions/
│   ├── evidence/
│   └── changes/
├── governance/
│   ├── policies/                   # chronione definicje polityk
│   ├── models/                     # zatwierdzone tożsamości i konfiguracje
│   ├── benchmarks/                 # niezmienne snapshoty ocen
│   └── calibrations/               # identyfikatory kalibracji decision models
├── refinements/
│   ├── accepted/                   # uzasadnienia, delty, oceny i dowody
│   ├── rejected/                   # trwałe sygnatury i decyzje, retencja wg polityki
│   └── checkpoints/                # pokrycie analizą, stan stabilizacji
├── projection-inputs/
│   └── enhanced-document/          # zaakceptowane adnotacje nawigacyjne i streszczenia AI
├── projections/
│   └── enhanced-document/          # wersjonowana definicja EDP
├── published/
│   └── current.json                # manifest wskazujący kompletną generację
└── .genesis/
    ├── builds/<generation>/edp/     # gotowe index.md i katalogi lokalne
    ├── staging/                    # propozycje, jeszcze nie wiedza
    ├── cache/
    └── metrics/
```

To rozszerzenie struktury z 4.1, a nie osobny format workspace. Fizyczna lokalizacja `published/` może być inna; kontrakt wymaga jedynie atomowego opublikowania kompletnego manifestu. Ścieżki z `<generation>` są symboliczne.

Indeks strukturalny w `sources/` zawiera dane wynikające z normalizacji (adresy, nagłówki, mapy stron). Opisy generowane przez AI trafiają po zatwierdzeniu do `projection-inputs/` lub kanonicznych artefaktów, zależnie od rodzaju informacji. Gotowe indeksy EDP są ich odtwarzalną materializacją. Nie należy przechowywać jedynej kopii zaakceptowanego streszczenia w usuwalnym cache: odbudowa projekcji nie może wymagać ponownego losowego generowania tekstu przez LLM.

Historia modyfikacji może być fizycznie indeksowana w SQLite lub plikach JSONL, ale zaakceptowane uzasadnienia, sygnatury treści i niezbędne odrzucone propozycje muszą przetrwać restart i odbudowę. Przy danych wrażliwych stosuje się retencję, kontrolę dostępu i hashe zamiast przechowywania całej odrzuconej treści. Git nie jest mechanizmem usuwania sekretów z historii.

## 5. Model wiedzy

### 5.1. Typy podstawowe

| Typ | Znaczenie |
|---|---|
| Document | Tożsamość logicznego dokumentu. |
| DocumentRevision | Konkretna wersja jego zawartości. |
| SourceFragment | Strona, blok, komórka tabeli, region grafiki lub zakres tekstu. |
| Artifact | Stabilna tożsamość obiektu dziedzinowego. |
| Mention | Wystąpienie artefaktu w konkretnym fragmencie. |
| Assertion | Twierdzenie o artefakcie lub relacji, z kontekstem i statusem. |
| Relation | Typowane powiązanie artefaktów; może być reprezentowane jako twierdzenie. |
| Evidence | Referencja do źródła wspierającego lub podważającego twierdzenie. |
| ArtifactRevision | Stan reprezentacji artefaktu w konkretnym snapshocie. |
| ExtractionRun | Pochodzenie procesu ekstrakcji: model, analizator, konfiguracja, wejście. |
| ProjectionDefinition | Programowalna definicja reprezentacji wiedzy. |
| KnowledgeSnapshot | Ustalony stan repozytorium wskazany np. przez Git commit SHA. |

Typy dziedzinowe nie powinny być ograniczone do listy zaszytej w silniku. Wbudowane typy mogą obejmować `Person`, `Location`, `Event`, `Requirement`, `Decision`, `Organization` i `Component`. Użytkownik może definiować własne typy i relacje przez schematy oraz ontologie.

### 5.2. Artefakt i wystąpienie

Przykład fikcyjny. Plik `knowledge/artifacts/requirements/REQ-00042.md`:

```markdown
---
id: REQ-00042
type: Requirement
schema: genesis.requirement/v1
label: Uwierzytelnianie wieloskładnikowe
aliases: [MFA, 2FA]
status: active
---

# Uwierzytelnianie wieloskładnikowe

Wymaganie dotyczące sposobu uwierzytelniania użytkowników.
Szczegóły obowiązywania wynikają z powiązanych twierdzeń.
```

Artefakt nie powinien zawierać kopii wszystkich wystąpień, jeśli powodowałoby to ciągłe przepisywanie dużego pliku. Oddzielne rekordy `Mention` pozwalają dopisywać kolejne źródła i ograniczać konflikty Git. Aliasy są wskazówką do rozpoznania tożsamości, nie dowodem, że dwa pojęcia są zawsze równoważne.

Przykładowe wystąpienie:

```json
{
  "id": "MEN-00128",
  "artifact_id": "REQ-00042",
  "source": {
    "document_id": "DOC-001",
    "revision_id": "DOC-001-R1",
    "page": 42,
    "block_id": "B-004",
    "text_hash": "sha256:<hash>"
  },
  "role": "defines",
  "extraction_run_id": "RUN-00018"
}
```

**Przykład B — osoba i jej wystąpienia.** W Księdze Rodzaju Abram i Abraham są przedstawieni jako ta sama osoba (Rdz 17,5). Genesis nie powinien tworzyć dwóch niezależnych osób tylko dlatego, że zmieniła się nazwa używana w narracji.

Plik `knowledge/artifacts/persons/PER-ABRAHAM.md`:

```markdown
---
id: PER-ABRAHAM
type: Person
schema: genesis.person/v1
label: Abraham
aliases: [Abram]
domain: biblical-corpus
---

# Abraham

Postać występująca w korpusie biblijnym.
Imiona i relacje są dokumentowane przez odrębne twierdzenia.
```

```json
{
  "id": "MEN-ABR-001",
  "artifact_id": "PER-ABRAHAM",
  "source": {
    "document_id": "BIB-ED-A",
    "revision_id": "BIB-ED-A-R1",
    "locator": { "book": "GEN", "chapter": 17, "verse": 5 },
    "text_hash": "sha256:<hash>"
  },
  "surface_form": "Abram",
  "role": "name-change-context",
  "extraction_run_id": "RUN-BIB-001"
}
```

Rozszerzenie `locator` jest propozycją ogólnego mechanizmu adresowania źródeł, nie osobnym kontraktem wyłącznie dla Biblii. Pole `surface_form` należy wypełnić rzeczywistą formą z wybranego wydania. W innym fragmencie wzmianka może przyjąć formę Abraham. Wystąpienie nie jest nową osobą, a wzmianka o osobie nie dowodzi jej fizycznej obecności podczas zdarzenia.

### 5.3. Twierdzenia i dowody

Twierdzenie jest ważniejsze niż pojedyncze pole `status` w artefakcie, ponieważ umożliwia reprezentowanie różnych stanów i sprzecznych źródeł. Przykład:

```json
{
  "id": "AST-00281",
  "subject": "REQ-00042",
  "predicate": "requirement.modality",
  "object": { "type": "string", "value": "mandatory" },
  "valid_time": { "from": "2024-03-20", "to": null, "precision": "day" },
  "recorded_at": "2026-12-13T06:00:00Z",
  "status": "proposed",
  "evidence": ["EVD-00124"],
  "extraction_run_id": "RUN-00018"
}
```

`proposed` oznacza propozycję ekstrakcji, nie potwierdzony fakt. Warto rozdzielić status przeglądu (np. proposed/accepted/rejected) od statusu obowiązywania (valid/superseded/disputed/unknown). Pole ufności modelu, jeśli występuje, nie jest automatycznie skalibrowanym prawdopodobieństwem prawdziwości.

Dowód powinien umożliwiać powrót do konkretnej wersji źródła. Dla tekstu można zachować cytat lub zakres znaków; dla tabeli identyfikator wiersza i kolumny; dla obrazu region współrzędnych. Należy odróżniać „dokument twierdzi X” od „X jest prawdziwe”.

**Przykład B — twierdzenie genealogiczne.** Rdz 21,3 wskazuje na relację Abrahama i Izaaka. Rejestrujemy treść źródła, nie niezależnie zweryfikowany fakt historyczny:

```json
{
  "id": "AST-BIB-001",
  "subject": "PER-ABRAHAM",
  "predicate": "kinship.parent_of",
  "object": { "type": "artifact_ref", "value": "PER-ISAAC" },
  "valid_time": null,
  "recorded_at": "2026-12-13T07:00:00Z",
  "status": "proposed",
  "scope": "source-assertion",
  "evidence": ["EVD-GEN-21-3-A"],
  "extraction_run_id": "RUN-BIB-001"
}
```

Rekord dowodu wskazuje BIB-ED-A-R1, Rdz 21,3 oraz hash fragmentu. Akceptacja twierdzenia oznacza, że ekstrakcja wiernie reprezentuje tekst, nie że system rozstrzygnął jego historyczność. Późniejsze wystąpienia tej relacji mogą dostarczyć kolejnych dowodów bez tworzenia duplikatów krawędzi. `scope` i struktura adresu dowodu wymagają doprecyzowania w Core.

### 5.4. Identyfikacja artefaktów

Nowa wzmianka może oznaczać nowy obiekt, nowe wystąpienie istniejącego obiektu, zmianę jego stanu lub niejednoznaczność. Genesis powinien generować kandydatów przez indeks nazw, aliasów, typów, kontekstu, podobieństwa semantycznego oraz relacji. Dopiero potem należy podjąć decyzję o przypisaniu.

Scalenie i rozdzielenie artefaktów powinny być jawne i odwracalne na poziomie historii. Identyfikatory nie powinny zależeć wyłącznie od nazwy ani hasha zmiennego opisu. Można zastosować UUID/ULID wewnętrznie i przyjazne identyfikatory domenowe jako aliasy.

**Propozycja:** wynik niejednoznaczny pozostaje nierozstrzygnięty, zamiast wymuszać błędne scalenie. Dla encji krytycznych należy przewidzieć ręczną akceptację.

**Przykład B — tożsamość w niejednorodnym korpusie.** Identyczne imiona nie muszą oznaczać tej samej postaci (np. Józef z Księgi Rodzaju i Józef z Ewangelii Mateusza). Z kolei Jakub i Izrael mogą oznaczać tę samą postać w odpowiednim kontekście (Rdz 35,10), ale Izrael może także oznaczać lud lub inne pojęcie. Rozpoznawanie musi uwzględniać typ obiektu, księgę, relacje rodzinne i kontekst wypowiedzi. Nie należy scalać wszystkich wzmianek na podstawie słownika aliasów.

## 6. Czas, wersje i gałęzie

### 6.1. Cztery pojęcia czasu

| Wymiar | Znaczenie |
|---|---|
| Event time / valid time | Kiedy zdarzenie nastąpiło lub informacja obowiązywała. |
| Document time | Kiedy źródło powstało, zostało wydane lub zmienione. |
| Knowledge / transaction time | Kiedy informacja została zarejestrowana w Genesis. |
| Revision time | Kiedy zarejestrowano korektę lub nową wersję reprezentacji. |

Model bitemporalny wykorzystuje dwa zasadnicze wymiary: czas obowiązywania i czas rejestracji. Pozostałe daty stanowią metadane zdarzeń, źródeł i historii. Git nie zastępuje czasu dziedzinowego: dokument z 2020 r. może zostać zaimportowany po dokumencie z 2025 r.

Nie wszystkie daty muszą być dokładne. Model powinien obsługiwać przedziały, nieznane końce, dokładność do roku/miesiąca/dnia, relacje „przed” i „po” oraz brak ustalonego porządku. Kolejność stron nie dowodzi kolejności zdarzeń ani przyczynowości.

**Przykład B — czas narracji bez wymuszania dat bezwzględnych.** Rdz 12,4 podaje wiek Abrama przy opuszczeniu Charanu, a Rdz 21,5 wiek Abrahama przy narodzinach Izaaka. W obrębie tego źródła można wyprowadzić względną różnicę 25 lat (100 − 75), bez przypisywania zdarzeniom roku kalendarzowego.

| Wymiar | Przykład w korpusie |
|---|---|
| Czas narracyjny | Zmiana imienia przed narodzinami Izaaka według narracji Rdz 17–21. |
| Czas powstania tekstu | Nieznany lub określany przez oddzielne źródła i hipotezy badawcze. |
| Czas wydania | Data konkretnego wydania lub tłumaczenia, jeśli dostępna. |
| Czas rejestracji | Data importu do Genesis. |
| Czas korekty | Data zmiany błędnego przypisania wzmianki. |

Porządek ksiąg i wersetów to jeszcze osobna oś (pozycja tekstowa). Nie należy mylić go z chronologią opowieści, datą powstania tekstu ani historią Git. Warianty chronologii mogą być osobnymi projekcjami z deklarowanymi założeniami.

### 6.2. Git jako historia wiedzy

Git przechowuje snapshoty repozytorium, zmiany, gałęzie i scalenia. W chronologii zdarzeń można przetwarzać dokumenty w kolejności wynikającej z dat, jeśli jest znana, ale nie należy sztucznie zmieniać historii importu, gdy odkryto starsze źródło.

Przykładowa strategia gałęzi:

```text
main                         zaakceptowana wiedza
  ├─ ingest/DOC-005           propozycje po imporcie
  ├─ analysis/run-019         alternatywna analiza
  └─ hypothesis/HYP-003       wariant interpretacji
```

**Otwarte:** autor zakłada wykorzystanie gałęzi i hierarchii czasu. Proponuje się używać gałęzi do wariantów stanu wiedzy, a czas obowiązywania zachowywać jawnie w rekordach. Nie przesądza to, czy wybrane domeny będą potrzebować dodatkowych gałęzi chronologicznych.

Scalanie plików przez Git nie gwarantuje semantycznej poprawności. Merge może wymagać sprawdzenia referencji, duplikatów, konfliktów twierdzeń i nakładających się przedziałów obowiązywania. Przy przywracaniu wcześniejszego stanu nie należy automatycznie traktować wszystkich wycofanych twierdzeń jako fałszywych.

## 7. Proces pozyskiwania wiedzy

### 7.1. Import dokumentu

Użytkownik umieszcza plik w workspace i rejestruje go przez CLI. Ingestion Engine sprawdza typ, hash, metadane, tożsamość dokumentu oraz dostępność wcześniejszych wersji. Identyczny plik można pominąć lub zapisać jako odrębne wystąpienie źródła, zależnie od polityki.

Następnie konwersja tworzy Markdown, bloki, tabele, grafiki, współrzędne i indeks. Dla skanów może być wymagany OCR, a dla wybranych obrazów analiza multimodalna. Uszkodzone strony powinny być oznaczone, a nie pominięte bez informacji.

### 7.2. Przebiegi analizatorów

| Etap | Wejście | Rezultat | LLM |
|---|---|---|---|
| Pass 0: Normalize | Plik | Strony, bloki, metadane, hashe | Opcjonalnie |
| Pass 1: Extract | Bloki i kontekst sekcji | Lokalne artefakty, wzmianki, twierdzenia | Zwykle |
| Pass 2: Resolve | Lokalne obiekty i istniejące indeksy | Stabilne tożsamości, kandydaci | Selektywnie |
| Pass 3: Relate | Artefakty i źródła | Relacje oraz dowody | Selektywnie |
| Pass 4: Temporal | Daty, zdarzenia, twierdzenia | Przedziały i porządek częściowy | Selektywnie |
| Pass 5: Reconcile | Nowe i istniejące twierdzenia | Sprzeczności, zmiany, propozycje | Selektywnie |
| Pass 6: Validate | Wynik analizy | Raport i poprawna delta | Głównie nie |
| Pass 7: Commit | Zaakceptowana delta | Snapshot repozytorium | Nie |
| Pass 8: Project | Snapshot i delta | Nowe wersje projekcji | Zależnie od definicji |

Etapy są logiczne, nie wszystkie muszą stanowić odrębne wywołania LLM. Dla długiego dokumentu ekstrakcja może być równoległa, a deduplikacja i relacje między sekcjami realizowane w kolejnych przebiegach.

### 7.3. Wykorzystanie istniejących zasobów

Analizator nie dostaje całego repozytorium w prompcie. Otrzymuje wybrane artefakty, aliasy, relacje, twierdzenia i fragmenty źródeł, pobrane z projekcji właściwych dla konkretnego zadania. Na przykład analizator wymagań może korzystać z indeksu identyfikatorów wymagań, grafu zależności i projekcji temporalnej.

Każdy przebieg powinien zapisać, z jakiego snapshotu i jakich wyników wyszukiwania korzystał. Jeśli repozytorium zmieniło się przed akceptacją delty, należy zweryfikować jej założenia ponownie lub przeprowadzić semantyczny rebase.

**Przykład B — import kolejnej księgi.** Gdy po Księdze Rodzaju importowana jest Ewangelia Mateusza, analizator genealogii (Mt 1,2) wyszukuje istniejące artefakty Abrahama, Izaaka i Jakuba oraz ich relacje. Nowy fragment może potwierdzać relację w kontekście innego źródła lub dostarczać nowej wzmianki. Nie ma potrzeby ponownie analizować wszystkich rozdziałów Księgi Rodzaju. W przypadku niejednoznacznych identyfikacji wykorzystywane są kandydaci i dowody, a nie automatyczne scalenie.

Ekstrakcję można rozdzielić na analizator struktury ksiąg, encji i aliasów, relacji genealogicznych, zdarzeń, miejsc, tematów, wypowiedzi oraz na analizator odniesień między księgami. Rozpoznanie odnośnika jawnego i podobieństwa tematycznego to różne operacje. Pierwsze może wynikać z tekstu, drugie jest wnioskiem analitycznym wymagającym oznaczenia metody.

### 7.4. Cache analizatorów

Należy rozdzielić ekstrakcję lokalną, zależną głównie od treści bloku, od uzgadniania z istniejącą wiedzą. Dzięki temu zmiana istniejącego artefaktu nie musi powodować ponownej ekstrakcji całej strony.

Klucz cache może obejmować hash treści, kontekstu, schematu, wersji analizatora, modelu, konfiguracji i promptu. Dla wyszukiwania trzeba dodatkowo uwzględniać możliwość pojawienia się nowych pasujących wyników. Zapisany wcześniej wynik AI może być użyty ponownie, ale ponowne wywołanie tego samego modelu nie gwarantuje identycznego rezultatu.

### 7.5. Bootstrap nawigacji i analiza z istniejącą wiedzą

`genesis-analyze` jest producentem semantycznych danych wejściowych dla EDP, a zarazem jej konsumentem. Przy pierwszym imporcie używa taniego indeksu strukturalnego utworzonego przez `ingest` (nagłówki, strony, zakresy, szacunkowe tokeny). Ekstrakcja lokalna tworzy tymczasowe adnotacje i kandydatów; etap resolution pobiera z opublikowanego snapshotu istniejące artefakty, aliasy, opisy i źródła. Nie odczytuje całej bazy. Po zaakceptowaniu delty `project` buduje wzbogaconą lokalną reprezentację.

Przebieg analizy zapisuje `base_commit`, identyfikatory wybranych zasobów i rewizji, wersję selektora oraz zakres pokrycia. Nowy dokument może wpłynąć na wcześniej utworzony opis nawet bez zmiany jego pliku źródłowego: np. nowa polityka bezpieczeństwa zmienia kontekst wymagania, a kolejna księga lub komentarz dostarcza odwołania do wcześniejszej postaci. W takich przypadkach unieważnienie obejmuje właściwe selektory i zależności, nie cały korpus.

Brak wyniku w indeksie nie jest dowodem nieistnienia informacji. Przy zadaniu wymagającym kompletności analizator uruchamia szerszy przegląd, pełnotekstowe wyszukiwanie lub kontrolowany skan źródeł. Odnotowuje, co zostało przejrzane, a co pozostało poza budżetem.

## 8. Knowledge Delta

Knowledge Delta jest logicznym zbiorem zmian między dwoma stanami wiedzy. Nie jest wyłącznie tekstowym `git diff`. Powinna opisywać znaczenie zmian w modelu dziedzinowym.

Przykładowe operacje: `ArtifactCreated`, `ArtifactUpdated`, `ArtifactMerged`, `ArtifactSplit`, `ArtifactRetired`, `MentionAdded`, `MentionRemoved`, `AssertionAdded`, `AssertionInvalidated`, `RelationCreated`, `RelationRemoved`, `EvidenceAdded`, `ConflictDetected`, `SourceRevisionAdded`.

```json
{
  "delta_id": "DELTA-00091",
  "base_commit": "<base-sha>",
  "target_commit": "<target-sha>",
  "operations": [
    {
      "op_id": "OP-001",
      "type": "MentionAdded",
      "artifact_id": "REQ-00042",
      "mention_id": "MEN-00128"
    },
    {
      "op_id": "OP-002",
      "type": "AssertionAdded",
      "artifact_id": "REQ-00042",
      "assertion_id": "AST-00281"
    }
  ]
}
```

`target_commit` jest znany po utworzeniu commitu; powyższa koperta jest przykładem delty wykonawczej. Jeśli delta jest zapisywana w tym samym commicie, nie może zawierać własnego hasha commitu (zależność cykliczna). Można zapisać operacje z `base_commit` i przypisać hash docelowy w manifestach wykonania.

**Przykład B — delta po imporcie Mateusza.** Abraham jest już w repozytorium po analizie Księgi Rodzaju. Kolejna księga dostarcza nową wzmiankę oraz niezależne twierdzenie źródłowe. Poniżej skrócona koperta wykonawcza; pozostałe operacje (źródło, dowody, inne osoby) pominięto dla czytelności.

```json
{
  "delta_id": "DELTA-BIB-002",
  "base_commit": "<B1-sha>",
  "target_commit": "<B2-sha>",
  "operations": [
    {
      "op_id": "OP-BIB-001",
      "type": "MentionAdded",
      "artifact_id": "PER-ABRAHAM",
      "mention_id": "MEN-MAT-1-2-ABR"
    },
    {
      "op_id": "OP-BIB-002",
      "type": "AssertionAdded",
      "artifact_id": "PER-ABRAHAM",
      "assertion_id": "AST-MAT-1-2-PARENT"
    }
  ]
}
```

Projekcja genealogiczna może zachować tę samą logiczną krawędź Abraham → Izaak, aktualizując jedynie listę źródeł ją wspierających. Projekcja wystąpień dodaje nowy wiersz; chronologia życia nie musi się zmienić. Zmiana dowodu nie jest równoznaczna ze zmianą zdarzenia.

### 8.1. Właściwości delty

- stabilna identyfikacja operacji, umożliwiająca idempotentne zastosowanie;
- obsługa dodawania, aktualizacji i usuwania, a nie tylko append;
- możliwość ustalenia dotkniętych artefaktów, typów i przedziałów czasu;
- dostęp do wartości poprzedniej i nowej lub referencji do nich;
- rozróżnienie zmiany faktu dziedzinowego od korekty reprezentacji;
- zachowanie pochodzenia i polityki akceptacji.

Git jest mechanizmem wersjonowania snapshotów, nie pełnym Event Store. Genesis może wyliczać delty z różnic snapshotów albo prowadzić dodatkowy jawny rejestr zdarzeń. W MVP należy wybrać jedno autorytatywne podejście, aby uniknąć dwóch niespójnych historii.

## 9. Framework programowania projekcji

To centralny element Genesis. Projekcja nie jest nazwą konkretnego indeksu ani ograniczonym zestawem wbudowanych widoków. Jest rozszerzalnym, programowalnym kontraktem transformacji wiedzy. Użytkownik może dostarczyć własną implementację, a framework odpowiada za jej wykonanie, zależności, wersjonowanie i cykl życia.

### 9.1. Formalna definicja

Dla danej projekcji `P`:

```text
P = F(K, D, C, V, E)

K — snapshot kanonicznej wiedzy
D — wejściowe projekcje i inne jawnie zadeklarowane zależności
C — konfiguracja i parametry projekcji
V — wersja definicji, schematu oraz implementacji
E — zewnętrzne dane i środowisko wykonania, jeśli są używane
```

W przypadku funkcji deterministycznej identyczne wejście powinno prowadzić do równoważnego wyniku. Projekcje korzystające z AI, aktualnych danych zewnętrznych albo losowości muszą deklarować niedeterministyczność. Jeżeli wymagana jest dokładna odtwarzalność historyczna, ich zaakceptowane wyniki lub odpowiedzi zewnętrzne należy zachować w trwałym magazynie.

### 9.2. Kontrakt projekcji

| Element | Odpowiedzialność |
|---|---|
| Identity | Unikalny identyfikator definicji i instancji projekcji. |
| Input contract | Typy artefaktów, selektory, wymagane pola, zależności. |
| Output contract | Schemat wyjściowy i semantyka wyniku. |
| Transformer | Logika przekształcenia wiedzy. |
| Delta handler | Opcjonalna obsługa przyrostowych zmian wejścia. |
| Materializer | Publikacja wyniku do pamięci, pliku, bazy lub API. |
| Validator | Kontrola poprawności i niezmienników. |
| Version | Wersja kodu, kontraktu i konfiguracji. |
| Invalidation policy | Warunki utraty aktualności i ponownego obliczenia. |
| Provenance | Ścieżka pochodzenia wyniku do wejść i źródeł. |
| Execution policy | Tryb wykonania, timeout, limity, uprawnienia, retry. |

Proponuje się rozdzielenie czystej transformacji od materializacji do konkretnego silnika. Projekcja grafowa może wyprodukować logiczny zbiór węzłów i krawędzi, a adapter materializować go do Neo4j, PostgreSQL lub pliku. Złożone projekcje mogą jednak wymagać wyspecjalizowanego adaptera i deklarować taką zależność.

### 9.3. Deklaratywna definicja

Przykład proponowanego pliku `projections/requirement-impact/projection.json` (nie jest to zatwierdzony format):

```json
{
  "id": "requirement-impact",
  "version": "1.0.0",
  "description": "Analiza wpływu zmiany wymagania",
  "implementation": "builtin:requirement-impact",
  "inputs": {
    "artifacts": ["Requirement", "Component", "Decision"],
    "relations": ["DEPENDS_ON", "IMPLEMENTED_IN", "MODIFIED_BY"],
    "projections": ["requirements-graph", "requirements-timeline"]
  },
  "output_schema": "schemas/requirement-impact.v1.json",
  "execution": {
    "mode": "lazy",
    "incremental": true,
    "deterministic": true
  },
  "materializer": "postgresql",
  "invalidation": "tracked-inputs-and-selectors"
}
```

Definicja projekcji jest wersjonowanym zasobem. Może również mieć własną reprezentację jako artefakt wiedzy, aby agent AI mógł wyszukiwać dostępne metody analiz. Wykonanie wymaga jednak zatwierdzonej definicji i odpowiednich uprawnień, a nie tylko obecności jej opisu w repozytorium.

**Przykład B — genealogia z dowodami.** Ten sam format definicji, bez rozszerzania Core o kod specyficzny dla Biblii:

```json
{
  "id": "biblical-genealogy",
  "version": "1.0.0",
  "description": "Relacje genealogiczne według wybranych źródeł",
  "implementation": "plugin:biblical-genealogy",
  "inputs": {
    "artifacts": ["Person"],
    "relations": ["kinship.parent_of", "genealogy.ancestor_of"],
    "projections": ["entity", "evidence"]
  },
  "output_schema": "schemas/genealogy.v1.json",
  "execution": {
    "mode": "eager",
    "incremental": true,
    "deterministic": true
  },
  "materializer": "neo4j",
  "invalidation": "tracked-inputs-and-selectors"
}
```

Projekcja grupuje zaakceptowane twierdzenia źródłowe i ich dowody, a nie generuje relacji genealogicznych przez LLM. Może przechowywać oddzielnie rodzicielstwo i pozycję w genealogii, ponieważ lista przodków nie musi reprezentować wszystkich biologicznych pokoleń. `incremental: true` oznacza deklarację możliwości implementacji, którą trzeba zweryfikować testami. Neo4j można zastąpić PostgreSQL lub eksportem JSON, jeśli materializatory zapewniają odpowiednią semantykę.

### 9.4. Projection SDK

Pierwsza wersja SDK powinna być możliwie mała. Proponowane operacje logiczne:

| Operacja | Znaczenie |
|---|---|
| Describe | Deklaracja wejść, wyjść i możliwości projekcji. |
| Build | Pełna transformacja wskazanego snapshotu. |
| ApplyDelta | Opcjonalna transformacja zmiany przy użyciu poprzedniego stanu. |
| Validate | Walidacja wyniku przed publikacją. |
| Explain | Wyjaśnienie pochodzenia wyniku i zależności. |

Runtime dostarcza projekcji interfejs odczytu wiedzy, wejściowych projekcji i kontekstu wykonania. Nie powinna ona wymagać bezpośredniego dostępu do plików Git ani znać szczegółów przechowywania repozytorium. Runtime może śledzić odczyty i rejestrować zależności.

Materializator powinien mieć osobny kontrakt obejmujący przygotowanie docelowej generacji, zapis, walidację, publikację i usunięcie nieudanej generacji. Implementacje nieobsługujące `ApplyDelta` mogą być poprawnymi projekcjami — wymagają po prostu pełnego przeliczenia właściwego zakresu.

### 9.5. Projekcje wbudowane i własne

| Projekcja | Przykładowy wynik | Możliwy silnik |
|---|---|---|
| Entity | Katalog encji, aliasy, klasyfikacja | PostgreSQL, pliki |
| Graph | Węzły, relacje i ścieżki zależności | Neo4j, PostgreSQL |
| Temporal | Zdarzenia, okresy ważności, stan na dzień | PostgreSQL |
| Spatial | Lokalizacje, regiony, relacje przestrzenne | PostGIS |
| Semantic | Embeddingi artefaktów, twierdzeń i fragmentów | pgvector |
| Full-text | Wyszukiwanie słów, identyfikatorów i cytatów | PostgreSQL FTS |
| Hierarchical | Drzewa wymagań, taksonomie, rozdziały | Pliki, PostgreSQL |
| Contradiction | Zestawienia niezgodnych twierdzeń | Reguły, SQL, AI |
| Impact | Konsekwencje zmiany artefaktu | Graf i reguły |
| Evidence | Łańcuchy dowodowe i pochodzenie | Graf, SQL |
| Perspective | Twierdzenia według źródła, uczestnika lub założeń | Reguły i filtry |
| Context | Wybrany podgraf i dowody dla konkretnego zadania AI | Pamięć, API |
| Custom | Dowolna reprezentacja domenowa | Adapter użytkownika |

Projekcja przyczynowa może reprezentować twierdzenia o przyczynach, ale nie powinna automatycznie uznawać następstwa czasowego za związek przyczynowy.

**Przykład B — biblioteka projekcji dla Biblii.**

| Projekcja | Rezultat | Charakter transformacji |
|---|---|---|
| Person occurrences | Wszystkie wzmianki o osobie, według księgi i wydania | Deterministyczna |
| Genealogy | Sieć genealogii wraz z podstawą źródłową | Deterministyczna |
| Narrative timeline | Częściowy porządek zdarzeń, przedziały i wiek względny | Reguły, z jawnymi założeniami |
| Journeys | Miejsca i kolejne etapy podróży opisanych w tekście | Reguły; bez zgadywania tras |
| Historical geography | Kandydaci lokalizacji z odrębnych źródeł geograficznych | Zależna od danych i ich wersji |
| Theme occurrences | Rozkład tematów, np. przymierza lub przebaczenia | Zależna od klasyfikatora |
| Cross references | Jawne cytaty, odniesienia oraz osobno podobieństwa | Mieszana |
| Parallel narratives | Zestawienia relacji o tym samym lub podobnym zdarzeniu | Mieszana |
| Edition comparison | Różnice tekstowe i semantyczne pomiędzy wydaniami | Mieszana |
| Interpretive perspectives | Porównanie interpretacji według wybranych komentarzy | Zależna od źródeł i metod |

Niektóre projekcje (np. tematy) mogą operować na zaakceptowanych adnotacjach, co pozwala deterministycznie liczyć wyniki bez powtórnego angażowania AI. W przypadku klasyfikacji wykonywanej podczas projekcji należy zachować wynik niedeterministyczny oraz wersję klasyfikatora.

### 9.6. Kompozycja projekcji

```mermaid
flowchart LR
    K[Knowledge Snapshot] --> E[Entity]
    K --> T[Temporal]
    E --> G[Requirements Graph]
    K --> S[Semantic]
    G --> I[Impact Analysis]
    T --> I
    T --> C[Contradictions]
    E --> C
    I --> A[Agent Context]
    C --> A
    S --> A
```

Przykładowo projekcja analizy wpływu korzysta z grafu wymagań oraz chronologii. Następna projekcja zestawia wynik z potencjalnymi sprzecznościami. Agent otrzymuje końcową reprezentację dopasowaną do zadania.

Kompozycja powinna zachować wersje, zakresy, schematy oraz pochodzenie wszystkich wejść. Zależności między projekcjami w pierwszej wersji tworzą DAG. Cykle należy odrzucać; ewentualne obliczenia iteracyjne do punktu stałego mogą zostać dodane później jako osobny, kontrolowany typ wykonania.

**Przykład B — kompozycja projekcji literackich.**

```mermaid
flowchart LR
    K[Snapshot korpusu] --> E[Encje]
    K --> V[Wystąpienia]
    K --> D[Dowody]
    E --> G[Genealogia]
    D --> G
    K --> T[Chronologia narracyjna]
    K --> H[Tematy]
    E --> J[Podróże]
    T --> J
    G --> C[Kontekst postaci]
    V --> C
    T --> C
    H --> C
    D --> C
```

Złożona projekcja `person-context` może przyjmować `person_id`, zakres ksiąg, wydanie i dopuszczalne klasy interpretacji. Dla Abrahama zwraca wystąpienia, relacje rodzinne, zdarzenia, miejsca i tematy, z referencjami do dowodów. Ten sam kod powinien działać dla dowolnej osoby w korpusie, a nie tylko dla Abrahama. Wybór ksiąg jest filtrem wejściowym i wpływa na klucz cache.

### 9.7. Projekcje trwałe i dynamiczne

| Tryb | Kiedy powstaje | Charakterystyka |
|---|---|---|
| Eager | Po zaakceptowaniu zmian | Szybki odczyt, większy koszt aktualizacji. |
| Lazy | Przy pierwszym zapytaniu | Mniejszy koszt zapisu, możliwe oczekiwanie przy odczycie. |
| Streaming | Wraz z napływem kolejnych delt | Przydatne dla ciągłej aktualizacji wybranych modeli. |
| Ephemeral | Dla pojedynczego zadania | Tymczasowy wynik, opcjonalne zachowanie do audytu. |
| Historical | Dla wybranego snapshota lub daty | Analiza historyczna i porównania. |

Parametry konkretnej instancji projekcji (np. zakres dat i typy wymagań) są częścią jej tożsamości wykonawczej. Projekcja dynamiczna może zostać później zapisana jako trwała definicja, przetestowana i zarejestrowana do wielokrotnego użytku.

### 9.8. Proponowany wyróżnik Genesis

Genesis ma pozwalać programować nie tylko pozyskiwanie wiedzy, lecz również jej reprezentacje, przepływy i sposoby interpretacji. Projekcja jest jednostką rozwoju systemu, zbliżoną do modułu programu.

Nie zakłada się, że jest to potwierdzona nowość naukowa lub patentowa. Wartość projektu będzie wynikała z jakości i spójności konkretnej implementacji kontraktu projekcji.

### 9.9. Enhanced Document Projection (EDP)

**Założenie autora:** inteligentny indeks Markdown, który pozwala AI wybierać istotne fragmenty dużych dokumentów i powiązane artefakty przed ich otwarciem. Genesis rozszerza dotychczasowe podejście autora o hierarchię indeksów, metadane tokenowe, relacje i kontrolowaną ewolucję opisów.

EDP jest wbudowaną lokalną projekcją, nie obowiązkowym serwisem RAG. Można ją przeglądać przez zwykły odczyt plików, CLI, MCP lub API. `genesis-analyze` odpowiada za pozyskanie i wzbogacenie danych semantycznych, `genesis-project` za ich materializację, `genesis-navigate` za selekcję ścieżek, a `genesis-context` za budowanie kontekstu. Nazwy oznaczają logiczne moduły, nie koniecznie odrębne binaria.

```text
edp/
├── index.md                      # instrukcja nawigacji i katalog grup
├── manifest.json                 # snapshot, schemat, tokenizer, kompletność
├── documents/
│   └── DOC-001/
│       ├── index.md
│       ├── summary.md
│       ├── sections/
│       │   └── SEC-SECURITY/
│       │       ├── index.md
│       │       ├── summary.md
│       │       └── pages/0042/context.md
│       └── source-map.json
├── artifacts/
│   └── REQ-00042/
│       ├── index.md
│       ├── summary.L1.md
│       ├── summary.L2.md
│       ├── occurrences.md
│       ├── relations.md
│       └── timeline.md
└── navigation/
    ├── by-topic/index.md
    ├── by-entity/index.md
    ├── by-time/index.md
    └── by-evidence/index.md
```

Nie trzeba kopiować wszystkich źródeł do EDP. Lokalne linki i identyfikatory wskazują istniejące pliki w obrębie tego samego snapshotu lub referencje do wersjonowanego magazynu. Eksport przenośny powinien zawierać wszystkie wymagane pliki lub jednoznacznie oznaczać brakujące zasoby. Root index ma ograniczony rozmiar: duże listy dzielą się na shardy według domeny, typu, prefiksu lub zakresu czasu.

**Kontrakt wpisu indeksowego:** stabilny `resource_id`, ścieżka względna, rewizja, krótki opis semantyczny, aliasy/tematy, koszt odczytu i koszt poddrzewa, zakres źródłowy, istotne odnośniki do artefaktów, status pokrycia, identyfikator modelu generującego opis oraz informacja o świeżości. Markdown jest czytelnym interfejsem, manifest JSON zapewnia jednoznaczną interpretację maszynową. Opisy i metadane z obu formatów generuje się z jednego zatwierdzonego wejścia, aby uniknąć rozbieżności.

#### 9.9.1. Przykład A — indeks dokumentacji

```markdown
# SEC-SECURITY — bezpieczeństwo systemu
Snapshot: commit-a7 (przykład)
Zakres: DOC-001, strony 42–57
Opis: MFA, role administracyjne, wyjątki i historia zatwierdzania.

| Zasób | Opis | Tokeny pliku | Tokeny poddrzewa |
|---|---|---:|---:|
| [Authentication](authentication/index.md) | MFA i zasady sesji; zmiana obowiązku | 260 | 6200 |
| [Authorization](authorization/index.md) | Role, delegacje, wyjątki | 210 | 4700 |
| [REQ-00042](../../artifacts/REQ-00042/index.md) | Wymaganie MFA i dowody | 120 | 3200 |
```

Ścieżki są ilustracyjne; rzeczywisty materializator wylicza i testuje każdy link. Agent widzi, że pytanie o obowiązek MFA nie wymaga otwierania sekcji autoryzacji.

#### 9.9.2. Przykład B — indeks księgi lub fragmentu Biblii

```markdown
# GEN 12–22 — Abraham
Zakres: wydanie BIB-ED-A, Rdz 12–22
Opis: podróże, obietnica potomstwa, przymierze, zmiana imienia,
       relacje rodzinne i próba wiary; późniejsze interpretacje postaci.

| Zasób | Opis | Tokeny pliku | Tokeny poddrzewa |
|---|---|---:|---:|
| [GEN 17](chapters/017/index.md) | Przymierze i zmiana imion | 180 | 2100 |
| [GEN 22](chapters/022/index.md) | Próba Abrahama | 150 | 1800 |
| [PER-ABRAHAM](artifacts/PER-ABRAHAM/index.md) | Osoba, aliasy, wzmianki | 140 | 10484 |

Powiązane zakresy: Rz 4, Ga 3, Hbr 11, Jk 2.
Status: odwołania tematyczne; nie oznaczają automatycznie cytowania.
```

Wartości tokenowe są fikcyjne. W rzeczywistej projekcji odczyt dotyczy konkretnego wydania, jego numeracji i prawa dostępu do tekstu.

#### 9.9.3. Progressive Context Loading

Agent rozpoczyna od małego indeksu workspace. Następnie wybiera dokument, sekcję, artefakty, sąsiednie relacje i dopiero konkretne źródła. Może przechodzić pionowo (hierarchia) oraz poziomo (aliasy, wystąpienia, relacje, czas, temat, dowody). Dla przykładowego dokumentu technicznego o 700 tys. tokenów hipotetyczna ścieżka może wczytać 500 tokenów indeksu workspace, 1200 dokumentu, 2000 sekcji, 3000 artefaktów i 6500 dowodów: łącznie 13 200 tokenów treści. To 98,1% mniej niż jednokrotny odczyt całego tekstu, nie gwarantowana oszczędność kosztu całego zadania. Kolejne wywołania mogą ponownie przesyłać kontekst i powiększać koszt.

Zatrzymanie nawigacji następuje po spełnieniu kryteriów zadania, osiągnięciu limitu lub braku dalszych wiarygodnych ścieżek. Runtime powinien ujawnić nieprzeczytane zakresy istotne dla odpowiedzi. Pytanie „wymień wszystkie wystąpienia” wymaga innej polityki kompletności niż „podaj przykład”.

### 9.10. Token Awareness i Context Budget Manager

Każdy tekstowy zasób (strona, sekcja, indeks, opis, artefakt, lista wystąpień, relacji i wynik projekcji) ma koszt własny oraz koszt jego rozwinięcia. Tokeny nie są właściwością niezależną od modelu: zależą od tokenizera, serializacji, formatu wiadomości i ewentualnych narzędzi.

| Pole | Znaczenie |
|---|---|
| `self_tokens` | Liczba tokenów dokładnie określonej tekstowej reprezentacji pliku. |
| `children_tokens` | Suma kosztów unikalnych zasobów potomnych dla określonej polityki rozwinięcia. |
| `total_tokens` | Koszt własny i unikalni potomkowie, bez wielokrotnego liczenia tych samych zasobów. |
| `summary_tokens` | Koszt konkretnego poziomu skrótu. |
| `estimated_context_tokens` | Estymacja rzeczywistego requestu wraz z opakowaniem, metadanymi i instrukcjami. |
| `tokenizer_id`, `tokenizer_version` | Tożsamość tokenizera i wersja implementacji. |
| `content_hash`, `serialization` | Dokładne wejście użyte do pomiaru. |
| `measurement` | `exact` dla zdefiniowanego tekstu i tokenizera, `estimated` albo `unknown`. |

Przykładowy manifest artefaktu (liczby ilustracyjne):

```json
{
  "resource_id": "PER-ABRAHAM",
  "revision": 7,
  "tokenizer_id": "o200k_base",
  "tokenizer_version": "pinned-by-runtime",
  "measurement": "estimated",
  "serialization": "utf8-markdown-v1",
  "resources": [
    {"id":"abraham:summary", "path":"summary.md", "self_tokens":124},
    {"id":"abraham:content", "path":"content.md", "self_tokens":2840},
    {"id":"abraham:occurrences", "path":"occurrences.md", "self_tokens":4280},
    {"id":"abraham:relations", "path":"relations.md", "self_tokens":1420},
    {"id":"abraham:timeline", "path":"timeline.md", "self_tokens":1820}
  ],
  "total_tokens": 10484,
  "aggregation": "unique-resource-sum"
}
```

Analogicznie dla `REQ-00042` można przechowywać koszt `summary.md`, aktualnej treści wymagania, historii zmian, dowodów i relacji. `total_tokens` nie oznacza, że agent powinien przeczytać wszystkie reprezentacje: część z nich jest alternatywna lub powiela fakty. W produkcji każdy pomiar wiąże się z hashem konkretnego zasobu, a licznik całej zserializowanej paczki może różnić się od sumy liczników plikowych wskutek granic tokenizacji i separatorów.

Nie należy wliczać metadanych tokenowych rekurencyjnie w samych siebie. Proponowana konwencja: manifest przechowuje koszt treści wskazywanych zasobów, a jego własny koszt mierzony jest oddzielnie przez katalog nadrzędny lub w czasie składania requestu. Graf odnośników nie jest drzewem: agregacja ma określoną głębokość, typy krawędzi i zbiór odwiedzonych `(resource_id, revision)`. Odnośniki do źródła nie muszą automatycznie oznaczać pełnego włączenia źródła do poddrzewa.

#### 9.10.1. Planowanie kontekstu

Dostępny budżet wejścia wynosi w uproszczeniu: okno modelu minus instrukcje, historia rozmowy, schematy narzędzi, rezerwa odpowiedzi i bufor bezpieczeństwa. Dla 32 tys. tokenów hipotetyczna polityka rozdziela 1600 na indeksy, 4800 na artefakty, 3200 na relacje, 12 800 na dowody i 9600 na instrukcje i odpowiedź. To elastyczne pule, a nie obowiązkowe procenty. Limity dostawcy dotyczące wejścia i wyjścia należy sprawdzać oddzielnie.

Context Manager wybiera zasoby według istotności dla zadania, jakości dowodów, różnorodności, pokrycia i kosztu marginalnego po deduplikacji. Przykładowa heurystyka to `utility / incremental_tokens`, z obowiązkowymi dowodami i ograniczeniami zakresu. Nie wybiera zawsze najkrótszych zasobów: potrzebny kontrprzykład może być ważniejszy niż wiele krótkich streszczeń. W przypadku skanów, tabel i obrazów używa oddzielnych kosztorysów zależnych od modelu multimodalnego, a nie udaje dokładnej liczby tokenów tekstowych.

Po zmianie treści przelicza się tylko metadane pliku i dotknięte agregaty; zmiana tokenizera nie wymaga ponownej ekstrakcji semantycznej. Cache jest kluczowany przez hash, tokenizer i serializację. Genesis może przechowywać kilka pomiarów dla różnych rodzin modeli lub obliczać je na żądanie.

### 9.11. Multi-Resolution Knowledge Representation

| Poziom | Zawartość | Orientacyjny budżet na artefakt |
|---|---|---:|
| L0 | Nazwa, typ, słowa kluczowe, odnośnik | 20–50 tokenów |
| L1 | Krótki opis nawigacyjny, główne motywy | 50–150 |
| L2 | Rozwinięty opis, istotne twierdzenia i związki | 200–700 |
| L3 | Pełna reprezentacja artefaktu z historią i odnośnikami | zależny od artefaktu |
| L4 | Wybrane materiały źródłowe wraz z kontekstem | zależny od zadania |

L0–L4 to proponowany kontrakt logiczny, nie sztywne wielkości. L4 nie jest streszczeniem, lecz dostępem do dowodów. Każdy skrót zapisuje zakres, zachowane kluczowe twierdzenia, model i rewizję wejścia. Opis powinien być informacyjnie gęsty, a nie po prostu długi. Agent może odczytać L0 wielu obiektów, przejść do L1 kilku, a następnie pobrać dokładne dowody. Przy porównaniu wydań Biblii lub historii wymagań nie wolno kompresją ukrywać różnic, zakresów obowiązywania lub rozbieżnych interpretacji.

## 10. Runtime, zależności i kompilacja przyrostowa

### 10.1. Dwa różne grafy

Genesis powinien rozróżniać graf wiedzy (relacje dziedzinowe) od grafu kompilacji (zależności obliczeń). Zmiana relacji `DEPENDS_ON` w świecie dziedzinowym może powodować unieważnienie wyniku projekcji, ale oba grafy nie są tym samym.

```mermaid
flowchart TD
    S1[Blok dokumentu A] --> X1[Ekstrakcja A]
    S2[Blok dokumentu B] --> X2[Ekstrakcja B]
    X1 --> R1[Artefakt REQ-42]
    X2 --> R2[Artefakt EVT-18]
    R1 --> G[Graf wymagań]
    R2 --> T[Chronologia]
    G --> I[Analiza wpływu]
    T --> I
    R1 --> F[Indeks tekstowy]
```

Zmiana bloku A może wymagać ponownego wyliczenia ekstrakcji A, artefaktu REQ-42 i zależnych projekcji, bez ponownego odczytu bloku B. Jeżeli wynik ekstrakcji A po przeliczeniu pozostaje semantycznie identyczny, można zatrzymać propagację tej zmiany, zachowując ewentualną zmianę pochodzenia.

### 10.2. Zależności jawne i dynamiczne

- Zależność od konkretnego artefaktu pozwala reagować na jego zmianę.
- Zależność od selektora (np. wszystkie wymagania bezpieczeństwa) pozwala reagować również na pojawienie się nowych pasujących artefaktów.
- Zależność od wyniku innej projekcji pozwala propagować zmianę po jego przeliczeniu.
- Zależność od wersji implementacji, modelu, schematu lub konfiguracji unieważnia odpowiednie wyniki nawet bez zmiany dokumentów.

Samo śledzenie identyfikatorów zwróconych przez poprzednie zapytanie nie wystarcza. Przykład: projekcja sprzeczności odczytała wcześniej wszystkie znane twierdzenia o REQ-42. Nowe twierdzenie nie było obecne w poprzednim wyniku, ale może go zmienić. Runtime musi śledzić również zakresy zapytań lub stosować konserwatywną politykę unieważniania.

**Przykład B — invalidacja po nowym odwołaniu.** Projekcja wystąpień Abrahama w całym korpusie musi subskrybować selektor `Mention WHERE artifact_id = PER-ABRAHAM`, nie tylko listę wcześniej zwróconych rekordów. Dodanie Mt 1,2 zmieni jej wynik, mimo że żaden dotychczasowy rekord wzmianki nie został zmodyfikowany. Projekcja ograniczona do Księgi Rodzaju może pozostać bez zmian. Projekcja genealogii aktualizuje pochodzenie relacji, a projekcja jej topologii może zachować poprzedni wynik, jeśli nie zmieniły się węzły ani krawędzie. Rozróżnienie zależności od wartości i od pochodzenia pozwala uniknąć zbędnych przeliczeń bez utraty audytowalności.

### 10.3. Algorytm aktualizacji

1. Odczytaj docelowy commit i checkpoint projekcji.
2. Ustal semantyczną deltę, jeśli oba snapshoty i kontrakty są kompatybilne.
3. Wyznacz dotknięte zależności i kolejność topologiczną.
4. Wybierz `skip`, `incremental`, `rebuild` albo `defer` dla każdej instancji.
5. Uruchom niezależne zadania równolegle z ograniczeniami zasobów.
6. Zweryfikuj wyniki; zatrzymaj propagację niezmienionych wartości, o ile pochodzenie i kontrakt na to pozwalają.
7. Zapisz checkpoint i przygotuj manifest nowej generacji.
8. Opublikuj spójny zestaw wymaganych projekcji.

### 10.4. Checkpoint

Przykład proponowanego stanu operacyjnego:

```json
{
  "projection_id": "requirements-graph",
  "definition_version": "1.0.0",
  "input_commit": "<git-sha>",
  "definition_hash": "sha256:<hash>",
  "config_hash": "sha256:<hash>",
  "generation_id": "GEN-00091",
  "upstream_generations": [],
  "status": "ready"
}
```

Checkpoint powinien wiązać stan z konkretną gałęzią lub snapshotem, nie tylko z nazwą projekcji. Przejście na inną gałąź lub cofnięcie historii może wymagać użycia zachowanej generacji, wyliczenia delty między dowolnymi snapshotami albo pełnego rebuild.

## 11. Migracje i spójność

### 11.1. Trzy operacje

| Operacja | Powód | Przykład |
|---|---|---|
| Update | Zmieniła się wiedza wejściowa | Nowy dokument dostarcza 200 wymagań. |
| Migration | Zmienił się schemat lub kontrakt | Projekcja otrzymuje nowe pole ważności. |
| Rebuild | Brak kompatybilnego stanu lub potrzeba ponownej kompilacji | Usunięta baza Neo4j. |

Dodanie dokumentu jest normalnie aktualizacją przyrostową. Migracja w klasycznym rozumieniu zmienia sposób reprezentacji danych, a nie tylko ich zawartość.

Należy rozdzielić migracje kanonicznego modelu wiedzy od migracji projekcji i fizycznych schematów bazodanowych. Migracja kanoniczna powinna być zapisana w Git i przechodzić walidację. Migracja wyłącznie materializatora nie powinna zmieniać wiedzy źródłowej.

**Przykład B — trzy typy zmian w korpusie.** Import kolejnej księgi to `update`. Dodanie do projekcji genealogicznej pola `relation_kind` i rozróżnienie bezpośredniego rodzicielstwa od pozycji w genealogii to `migration`, o ile istniejące twierdzenia zawierają dane pozwalające to rozróżnić. Jeśli nie, potrzebna jest dodatkowa ekstrakcja lub oznaczenie `unknown`, a nie zgadywanie podczas migracji. Utrata bazy Neo4j to `rebuild` na podstawie zaakceptowanego snapshotu; nie powinna wymagać ponownego odczytania Biblii przez LLM.

### 11.2. Publikacja i odporność na błędy

Git, PostgreSQL i Neo4j nie oferują automatycznie wspólnej transakcji. Proponowany model wykorzystuje generacje i manifest publikacji:

1. Commit kanonicznej wiedzy zostaje zapisany.
2. Projekcje budują lub aktualizują przygotowaną generację poza aktywnym widokiem.
3. Walidatory sprawdzają kompletność wymaganych projekcji.
4. Runtime atomowo przełącza referencję manifestu na nową generację w pojedynczym magazynie metadanych.
5. Query API odczytuje wszystkie wymagane projekcje zgodnie z jednym manifestem.

Adapter musi rzeczywiście zapewnić izolację starego i nowego widoku (np. oddzielną generację lub wersjonowanie rekordów). Nie wystarczy zmienić samego manifestu po aktualizacji danych w miejscu, jeżeli wcześniejszy widok miał pozostać dostępny.

Jeżeli build się nie powiedzie, poprzedni opublikowany stan pozostaje dostępny. CLI powinien wskazać różnicę między `HEAD` repozytorium a `published_commit`. Ponowne uruchomienie wznawia pracę z checkpointów. Operacje aktualizacji muszą być idempotentne.

### 11.3. Usuwanie i korekty

Usunięcie dokumentu, korekta błędnego przypisania oraz wycofanie twierdzenia wymagają propagacji zmian ujemnych. Nie wolno usuwać artefaktu, jeśli istnieją inne niezależne źródła jego tożsamości lub obowiązywania. Usunięcie jednej wzmianki nie oznacza unieważnienia całej wiedzy o obiekcie.

Wymagania trwałego usunięcia danych wrażliwych mogą być sprzeczne z niezmienną historią Git. Potrzebna jest odrębna polityka retencji, przepisania historii i czyszczenia wszystkich projekcji, kopii, cache oraz magazynów binarnych.

## 12. CLI i konfiguracja

### 12.1. Przykładowa konfiguracja workspace

```json
{
  "version": 1,
  "workspace": {
    "name": "technical-documentation",
    "repository": ".",
    "default_branch": "main"
  },
  "sources": {
    "path": "sources",
    "originals": "object-store"
  },
  "knowledge": {
    "path": "knowledge",
    "schema": "schemas/core.v1.json",
    "ontology": "ontologies/project.v1.json"
  },
  "analysis": {
    "context_policy": "published-snapshot",
    "max_workers": 20,
    "review_policy": "risk-based"
  },
  "projections": {
    "path": "projections",
    "enabled": ["entity", "full-text", "semantic", "graph", "temporal"]
  },
  "runtime": {
    "state_dir": ".genesis",
    "publish_policy": "required-projections-ready"
  }
}
```

Konfiguracja ma charakter ilustracyjny. Adresy połączeń i sekrety powinny pochodzić z bezpiecznego magazynu konfiguracji, a nie być commitowane do Git.

**Przykład B — konfiguracja tego samego frameworka dla innej domeny.** W istniejącym `genesis.init.json` można zmienić wyłącznie konfigurację workspace, ontologii i aktywnych projekcji, pozostawiając wspólny runtime:

```json
{
  "version": 1,
  "workspace": { "name": "bible-study", "repository": ".", "default_branch": "main" },
  "sources": { "path": "sources", "originals": "object-store" },
  "knowledge": { "path": "knowledge", "schema": "schemas/core.v1.json", "ontology": "ontologies/biblical-corpus.v1.json" },
  "analysis": { "context_policy": "published-snapshot", "max_workers": 20, "review_policy": "risk-based" },
  "projections": {
    "path": "projections",
    "enabled": ["entity", "full-text", "semantic", "evidence", "biblical-genealogy", "narrative-timeline", "person-occurrences", "theme-occurrences"]
  },
  "runtime": { "state_dir": ".genesis", "publish_policy": "required-projections-ready" }
}
```

Konfiguracja zakłada zarejestrowanie odpowiednich definicji projekcji i analizatorów. Samo podanie nazwy nie instaluje pluginu. Przykładowy przebieg CLI znajduje się w sekcji 16.2.

### 12.2. Proponowane komendy

```bash
# Utworzenie workspace
 genesis init

# Rejestracja i normalizacja dokumentu
 genesis add ./incoming/specification.pdf

# Wstępny plan i analiza nowej wiedzy
 genesis plan
 genesis analyze

# Przegląd delty i akceptacja zmian
 genesis diff --knowledge
 genesis validate
 genesis commit

# Plan aktualizacji projekcji i wykonanie
 genesis plan --projections
 genesis build

# Stan i diagnostyka
 genesis status
 genesis projection list
 genesis projection explain requirements-graph
 genesis artifact show REQ-00042

# Operacje administracyjne
 genesis projection rebuild graph
 genesis projection migrate graph
```

Komenda `genesis apply` mogłaby orkiestracyjnie łączyć powyższe etapy, zatrzymując się w punktach wymagających zatwierdzenia. Rozdzielone komendy pozostają przydatne podczas debugowania i dużych importów.

Wstępny `plan` przed analizą zna liczbę zmienionych plików, stron i szacunkową pracę LLM. Dokładna lista artefaktów oraz wpływu na projekcje jest dostępna dopiero po wygenerowaniu delty.

### 12.3. Przykład wyniku planowania

```text
$ genesis plan --projections

Knowledge snapshot: <target-sha>
Published snapshot: <base-sha>

Delta:
  documents added:       1
  pages added:        1000
  artifacts created:   180
  mentions added:     2100
  assertions added:    420
  relations changed:   190

Projection plan:
  entity               incremental
  full-text            incremental
  semantic             incremental
  graph                incremental
  temporal             incremental
  spatial              skip
  impact-analysis      defer (lazy)

Plan status: ready
```

Wartości w przykładzie są fikcyjne. CLI powinien umożliwiać również maszynowy format JSON dla integracji z CI i agentami AI.

### 12.4. Konfiguracja nawigacji, doskonalenia i modeli systemowych

Poniższy fragment jest rozszerzeniem wcześniejszych przykładów `genesis.init.json`, wspólnym dla domeny technicznej i biblijnej. Należy go scalić z istniejącą konfiguracją, a nie traktować jako kompletny plik. Identyfikatory benchmarków i modeli są przykładowe, poza nazwą rodziny basal. Brak benchmarku albo adaptera powoduje odmowę automatycznego zapisu.

```json
{
  "profile": "local",
  "navigation": {
    "projection": "enhanced-document",
    "index_format": "markdown+json",
    "max_index_tokens": 2000,
    "tokenizers": ["o200k_base"],
    "default_context_budget": 32000,
    "reserve_output_tokens": 4000
  },
  "refinement": {
    "enabled": true,
    "during_read": "propose-only",
    "max_proposals_per_task": 3,
    "max_refinement_tokens_per_task": 8000,
    "max_attempts_per_resource_and_epoch": 2,
    "require_evidence": true,
    "persist_rejected_fingerprints": true
  },
  "governance": {
    "model_registry": "governance/models/registry.json",
    "benchmark_registry": "governance/benchmarks/",
    "policy": "governance/policies/evolution.v1.json",
    "allow_equal_quality_modification": false,
    "allow_lower_quality_modification": false,
    "allow_unknown_quality_modification": false,
    "allow_self_approval": false,
    "revision_context_depth": 10,
    "check_all_historical_hashes": true,
    "on_uncertainty": "review",
    "on_guard_failure": "defer"
  },
  "system_models": {
    "roles": {
      "knowledge.guard": {
        "adapter": "basal",
        "model": "Remek/basal-1.0-4.5B",
        "revision": "PIN_EXACT_MODEL_REVISION_BEFORE_USE",
        "calibration": "REQUIRE_VALIDATED_PROFILE",
        "fallback": "independent-review"
      },
      "knowledge.routing": {"adapter": "deterministic"},
      "knowledge.extraction": {"adapter": "llm", "model_ref": "approved-extractor"}
    }
  }
}
```

Wartości limitów są propozycją startową, nie wynikiem pomiarów. `on_guard_failure: defer` oznacza brak publikacji i przekazanie do kolejki, nie zgodę na pominięcie guarda. W konfiguracji produkcyjnej nie wolno stosować nieprzypiętych rewizji, placeholderów lub niesprawdzonego profilu kalibracji.

```bash
# Wbudowana lokalna projekcja i nawigacja
 genesis project build enhanced-document
 genesis navigate --query "historia wymagania MFA" --budget 16000
 genesis context plan --query "Abraham w Starym i Nowym Testamencie" --budget 32000
 genesis context inspect <resource-id> --tokenizer o200k_base

# Propozycje i kontrolowana ewolucja
 genesis discover list
 genesis refine plan --resource <id> --model <registered-model>
 genesis refine propose --resource <id> --base <commit>
 genesis guard check <proposal-id>
 genesis refine history <id>
 genesis refine apply <proposal-id>
 genesis refine status

# Administracja, benchmarki i testy
 genesis models list
 genesis models benchmark import <verified-snapshot.json>
 genesis models compare <model-a> <model-b> --task summarization
 genesis quality test --suite oscillation
 genesis quality test --suite context-navigation
```

Komendy są szkicem interfejsu. W szczególności `refine apply` nie pozwala ominąć polityki jakościowej, a import benchmarku wymaga uprawnień administratora oraz weryfikacji pochodzenia. `navigate` i `context` są opcjonalnymi narzędziami przy odczycie gotowych plików przez zwykłego agenta.

## 13. Wydajność i skalowanie

### 13.1. Gdzie prawdopodobnie powstaną koszty

Największym kosztem przy imporcie dokumentów może być LLM, konwersja skanów i analiza multimodalna. Przy dużej bazie istotne staną się również identyfikacja encji, wykrywanie sprzeczności, utrzymanie indeksów, liczba plików Git i aktualizacja projekcji globalnych. Kolejność bottlenecków należy potwierdzić pomiarami, a nie przyjmować z góry.

### 13.2. Model orientacyjny dla 1000 stron

Założenia eksperymentu, nie wyniki benchmarku:

| Parametr | Wartość |
|---|---:|
| Nowe strony | 1000 |
| Tokeny wejściowe na stronę i przebieg | 1000 |
| Tokeny wyjściowe na stronę i przebieg | 300 |
| Przebiegi LLM | 2 |
| Wywołania na stronę i przebieg | 1 |
| Średnia latencja wywołania | 10 s |
| Workery | 20 |
| Efektywny limit tokenów | 200 000 TPM |
| Efektywny limit zapytań | 300 RPM |

Daje to 2 000 000 tokenów wejściowych i 600 000 wyjściowych, łącznie 2,6 mln oraz 2000 wywołań. Przy uproszczonym modelu:

```text
T_tokens  = 2 600 000 / 200 000 = 13 min
T_workers = 2 × ceil(1000 / 20) × 10 s = 16 min 40 s
T_rpm     = 2000 / 300 = 6 min 40 s
T_LLM     >= max(T_tokens, T_workers, T_rpm)
          ≈ 16 min 40 s (orientacyjna dolna granica)
```

Jest to dolna granica dla idealnie rozłożonych zadań o podanych założeniach. Nie obejmuje importu, OCR, embeddingów, ponowień, synchronizacji, walidacji i materializacji. Dostawca może liczyć limity tokenów inaczej; model lokalny wymaga osobnego pomiaru przepustowości wejścia, generacji i batchowania.

Porównanie teoretyczne przy pozostałych założeniach bez zmian:

| Workery | Czas wynikający z workerów | Dolna granica całego etapu LLM |
|---:|---:|---:|
| 5 | 66 min 40 s | 66 min 40 s |
| 10 | 33 min 20 s | 33 min 20 s |
| 20 | 16 min 40 s | 16 min 40 s |
| 50 | 6 min 40 s | 13 min |
| 100 | 3 min 20 s | 13 min |

Zwiększanie liczby workerów przestaje pomagać, kiedy ograniczeniem staje się dostawca modelu lub etap synchronizacji. Koszt finansowy można szacować osobno: `input_tokens × stawka_input + output_tokens × stawka_output`, z odpowiednim przeliczeniem jednostek i doliczeniem pozostałych operacji.

### 13.3. Baza miliona stron

Jeśli istnieje milion stron, a nowy dokument ma 1000 stron, ponowne analizowanie 1 001 000 stron nie powinno być domyślną strategią. W idealnym przypadku ekstrakcja LLM obejmuje tylko 1000 nowych stron, co zmniejsza zakres ponownej ekstrakcji stron o około 99,9% w porównaniu z pełną analizą. Nie oznacza to automatycznie 1000-krotnego przyspieszenia całego systemu.

Koszt aktualizacji można rozłożyć następująco:

```text
T_update ≈ T_ingest(Δsources)
         + T_extract(Δfragments)
         + T_resolve(Δmentions, candidate_search)
         + T_validate(Δknowledge)
         + T_git(Δfiles)
         + T_project(affected_dependencies)
         + T_publish
```

Celem jest uzależnienie większości pracy od rozmiaru zmiany i jej rzeczywistego wpływu. Projekcje globalne (np. klasteryzacja całego grafu) mogą wymagać kosztownych przeliczeń. Wyszukiwanie kandydatów i utrzymanie indeksów również mogą zależeć od całkowitej wielkości bazy.

### 13.4. Optymalizacje

| Mechanizm | Oczekiwana korzyść |
|---|---|
| Content-addressed cache | Brak ponownej ekstrakcji niezmienionych fragmentów. |
| Batchowanie i workery | Większa przepustowość z zachowaniem limitów. |
| Selektywne modele LLM | Droższy model tylko dla niejednoznacznych przypadków. |
| Blokowanie kandydatów według typu i aliasów | Ograniczenie porównań encji. |
| Bulk upsert i transakcje paczkowe | Niższy koszt aktualizacji baz odczytowych. |
| Selektywna invalidacja | Mniej zbędnych przebudów. |
| Lazy projections | Brak kosztu nieużywanych analiz. |
| Checkpointy | Wznowienie bez powtarzania zakończonych etapów. |
| Sharding i magazyn obiektowy | Ograniczenie problemów dużych repozytoriów. |

Nie wszystkie projekcje muszą aktualizować się w tym samym tempie. Projekcja pełnotekstowa może być gotowa szybciej niż kosztowna analiza sprzeczności. Query API powinien informować o świeżości, a dla zadań wymagających spójności stosować wspólny opublikowany snapshot.

### 13.5. Plan benchmarków

Pomiary należy wykonać na przynajmniej trzech klasach danych: PDF tekstowy, PDF ze skanami i tabelami oraz dokumentacja wielowersyjna z dużą liczbą powtórzeń encji. Testy przy 100, 1000 i 10 000 stronach wejścia oraz rosnącej istniejącej bazie.

Metryki: czas każdego etapu, tokeny, koszt, przepustowość, użycie CPU/RAM/dysku, liczba zapytań, trafienia cache, liczba zmienionych rekordów, zakres invalidacji, opóźnienie publikacji, jakość ekstrakcji i Entity Resolution. Ważny jest test porównujący wynik przyrostowej aktualizacji z pełnym deterministycznym rebuild tego samego snapshotu.

Osobny scenariusz: dodanie dokumentu zawierającego nowe dowody do starych artefaktów, cofnięcie commitu, korekta tożsamości encji oraz usunięcie źródła. Te przypadki lepiej ujawniają błędy przyrostowości niż import całkowicie niezależnego dokumentu.

### 13.6. Benchmark domeny literackiej — cała Biblia

Druga domena referencyjna pozwoli zmierzyć inny profil obciążenia: długie, powtarzające się narracje, niejednoznaczne imiona, odwołania odległe o wiele ksiąg i różne typy chronologii. Nie należy utożsamiać liczby stron z liczbą sensownych fragmentów analizy.

Przykładowy, hipotetyczny model dla znormalizowanego korpusu (nie zmierzona wielkość konkretnego wydania):

| Parametr | Wartość testowa |
|---|---:|
| Tokeny samego tekstu | 1 200 000 |
| Fragmenty po grupowaniu wersetów | 1 500 |
| Średnie wejście pierwszego przebiegu (tekst + kontekst + instrukcje) | 1 200 tokenów |
| Średnie wyjście pierwszego przebiegu | 300 tokenów |
| Drugi przebieg tylko dla niejednoznacznych fragmentów | 300 wywołań |
| Średnie wejście / wyjście drugiego przebiegu | 1 500 / 200 tokenów |

Łącznie: 2 250 000 tokenów wejściowych, 510 000 wyjściowych, 2 760 000 tokenów oraz 1 800 wywołań. Przy 200 000 efektywnych TPM, 300 RPM, 20 workerach i średnio 10 s na wywołanie, orientacyjna dolna granica etapu LLM to `max(13,8 min; 6 min; 15 min) = 15 min`, przy idealnym wykorzystaniu workerów. Oddzielne etapy mogą mieć różne limity i latencje; import, embeddingi, uzgadnianie encji, walidacja i publikacja nie są wliczone. Nie jest to prognoza czasu pracy konkretnego modelu.

Scenariusze pomiarowe:

| Test | Co mierzyć |
|---|---|
| Import całego wydania od zera | Czas etapów, tokeny, liczbę artefaktów, rozmiar Git i projekcji. |
| Dodanie jednej księgi | Koszt nowych fragmentów, uzgadniania encji oraz propagacji zmian. |
| Dodanie innego tłumaczenia | Skuteczność powiązania wersetów i encji; brak utraty odrębności wydań. |
| Poprawa błędnego scalenia dwóch osób | Zakres delty ujemnej, przepięcie wzmianek i relacji. |
| Nowa projekcja tematyczna | Koszt jej pierwszego builda i późniejszych aktualizacji. |
| Usunięcie bazy grafowej | Czas rebuild bez ponownego angażowania LLM dla zaakceptowanej ekstrakcji. |

Zestaw jakościowy powinien zawierać ręcznie oznaczone osoby, aliasy, miejsca, relacje genealogiczne, odwołania do źródeł i przypadki niejednoznaczne. Mierzyć precision/recall/F1 ekstrakcji, jakość linkowania tożsamości, poprawność referencji, pokrycie fragmentów, liczbę fałszywych scaleń i zgodność wyników delta/rebuild. Interpretacje literackie i teologiczne wymagają osobnego protokołu oceny, a nie jednej etykiety prawda/fałsz.

### 13.7. Wydajność EDP, modeli decyzyjnych i refinementu

EDP wnosi początkowy koszt budowy streszczeń i indeksów, ale ma amortyzować go przez wielokrotne użycie. Należy rozdzielić: koszt pierwszego importu, aktualizacji indeksów, nawigacji, konsumowania kontekstu, walidacji odkryć i ponownej analizy przez lepszy model. Lokalny odczyt indeksu nie gwarantuje niskiej latencji LLM: koszt zależy też od liczby wywołań i ponownego przesyłania historii.

Przykład rachunku amortyzacji: załóżmy dodatkowy koszt przygotowania EDP równy 400 tys. tokenów, a średni koszt zadania bez EDP 40 tys. i z EDP 16 tys. tokenów, wliczając nawigację. Próg zwrotu w jednostkach tokenów to `ceil(400000 / (40000 - 16000)) = 17` zadań. Nie jest to próg finansowy, jeśli etapy używają modeli o różnych cenach lub różnej proporcji wejścia do wyjścia. W przypadku aktualizacji i refinementu należy uwzględnić dalsze koszty utrzymania. Wszystkie dane są hipotetyczne.

| Etap | Strategia optymalizacji |
|---|---|
| Liczenie tokenów | Cache per hash, tokenizer i serializacja; przeliczanie zmienionych zasobów. |
| Nawigacja | Małe shardy indeksów, lokalny katalog aliasów i odnośników, budżet na głębokość. |
| Quality Gate | Porównanie zatwierdzonych metadanych przed wywołaniem modeli. |
| Oscillation Gate | Hashe w indeksie historycznym; semantyczna ocena tylko niejednoznacznych kandydatów. |
| Decision Engine | Batch tam, gdzie wspiera go adapter; kalibracja, abstencja, eskalacja. |
| Refinement | Deduplikacja propozycji, osobne limity, priorytet braków i błędów o wysokim wpływie. |
| Reanalysis | Selekcja według braków pokrycia, zmiany ontologii, jakości modelu i wartości oczekiwanej. |

Ilustracyjny model: 10 tys. propozycji, z czego 70% odpada deterministycznie; z pozostałych 3000 model decyzyjny rozstrzyga 80%, a 600 trafia do droższej oceny. Nie oznacza to 94% oszczędności finansowych: zależy od kosztu każdej ścieżki, kalibracji oraz liczby błędów. W realnym benchmarku należy mierzyć czas p50/p95, koszty, fałszywe akceptacje i odrzucenia, odsetek abstencji oraz skuteczność w zależności od domeny i długości kontekstu.

### 13.8. Benchmarki jakościowe i nawigacyjne

Porównanie powinno obejmować wariant pełnotekstowy, hierarchiczne indeksy bez artefaktów, EDP z artefaktami, EDP z dodatkową projekcją semantyczną oraz EDP po kilku kontrolowanych rewizjach. Użyć tych samych pytań, źródeł, modelu i limitów kontekstu. Zbiór testowy powinien być zamrożony i nie może być jedynym zbiorem stosowanym do kalibracji modelu decyzyjnego.

| Metryka | Cel |
|---|---|
| Evidence recall | Odsetek istotnych dowodów faktycznie odnalezionych. |
| Answer groundedness | Zgodność odpowiedzi z dowodami, nie tylko płynność. |
| Context tokens / successful task | Łączny koszt wszystkich wywołań na poprawne zadanie. |
| Read amplification | Liczba i objętość odczytanych zbędnych zasobów. |
| False accept / false reject | Błędne decyzje guarda na niezależnie oznaczonych przykładach. |
| Oscillation escape rate | Powtórzone lub stylistycznie równoważne propozycje, które przeszły kontrolę. |
| Refinement yield | Zaakceptowane, wartościowe odkrycia na jednostkę kosztu. |
| Calibration / coverage | Skuteczność decyzji przy zadanym progu i odsetek automatycznie rozstrzygniętych przypadków. |

Dla dokumentacji technicznej testować wyjątki, zakres obowiązywania i usuwanie nieaktualnych wymagań. Dla Biblii testować aliasy, rozróżnianie osób, wyszukiwanie odwołań między księgami, pełność wyników i zachowanie różnic między źródłem a interpretacją. Nie należy uznawać odpowiedzi teologicznej za poprawną tylko dlatego, że pokrywa się z jednym komentarzem.

## 14. Współpraca z AI i agentami

### 14.1. AI jako wymienialny procesor wiedzy

Model językowy może uczestniczyć w ekstrakcji, rozpoznawaniu encji, budowaniu projekcji, planowaniu zapytań i generowaniu wniosków. Nie powinien być jedynym miejscem przechowywania wiedzy. Wymiana modelu nie może automatycznie wymuszać ponownej analizy wszystkich dokumentów, o ile użytkownik nie chce dokonać świadomej reekstrakcji.

Przykładowy przebieg zapytania: „Dlaczego zmieniono wymagania bezpieczeństwa i jakie konsekwencje miało to dla projektu?”.

Query Planner rozpoznaje zakres i wybiera właściwy snapshot, pobiera wymagania z indeksów, rozszerza je o relacje grafowe, rozwiązuje chronologię, pobiera sprzeczności oraz dowody i buduje kontekst dla LLM. Odpowiedź powinna wskazywać, które informacje pochodzą ze źródeł, które są wynikami reguł, a które stanowią interpretację modelu.

### 14.2. Agent programujący projekcję

Agent może wykryć, że istniejące projekcje nie odpowiadają na określony typ problemu. Może wówczas zaproponować nową definicję, kontrakt wyjściowy, kod transformacji i testy. Runtime uruchamia ją w izolowanym środowisku, a użytkownik lub polityka zatwierdzania decydują o rejestracji.

Przykład: agent projektuje projekcję pokazującą wszystkie wymagania zależne od decyzji konkretnego zespołu, których terminy zmieniały się w ostatnim kwartale i dla których brakuje dowodu zatwierdzenia. Nie zmienia kanonicznych artefaktów; tworzy nową perspektywę na istniejącą wiedzę.

Definicja projekcji może stać się trwałym, wersjonowanym zasobem, dostępnym innym agentom i aplikacjom. W ten sposób system może rozwijać swoje możliwości analityczne bez dodatkowego trenowania modeli.

**Przykład B — agent czytający Biblię.** Użytkownik pyta: „Jak zmienia się sposób przedstawiania Abrahama pomiędzy Księgą Rodzaju a Nowym Testamentem?”. Agent pobiera wystąpienia Abrahama z dwóch zakresów korpusu, kontekst perykop, powiązane tematy i twierdzenia z dowodami. Porównuje role postaci w poszczególnych źródłach, nie uznając podobieństwa tematycznego za dowód bezpośredniego cytowania. Jeżeli potrzebna analiza nie istnieje, może zaproponować projekcję `character-perspective-comparison` z parametrami `person_id`, `source_groups`, `theme_model_version` oraz listą dowodów wymaganych przy każdym wniosku.

Agent powinien rozróżniać tekst źródłowy, interpretację komentatora i własną syntezę. Jeśli w korpusie brakuje komentarzy historycznych lub naukowych, nie może przedstawiać ich jako odczytanej wiedzy.

### 14.3. Interfejs odczytu i zapisu

Proponowane możliwości udostępniane przez API, CLI lub MCP:

| Operacja | Cel |
|---|---|
| `search_artifacts` | Wyszukanie obiektów na podstawie tekstu, filtrów i podobieństwa. |
| `get_artifact` | Pobranie obiektu ze wskazanego snapshotu. |
| `get_timeline` | Pobranie chronologii wystąpień i twierdzeń. |
| `traverse` | Eksploracja relacji z ograniczeniem głębokości i zakresu. |
| `get_evidence` | Powrót do konkretnego materiału źródłowego. |
| `list_projections` | Odkrywanie dostępnych metod reprezentacji wiedzy. |
| `run_projection` | Wykonanie projekcji z parametrami. |
| `explain_projection` | Ustalenie wersji, wejść i pochodzenia wyniku. |
| `propose_change` | Złożenie propozycji zmiany kanonicznej wiedzy. |
| `propose_projection` | Złożenie propozycji nowej definicji projekcji. |

Operacje mają charakter koncepcyjny. API powinno rozróżniać uprawnienia do odczytu, uruchamiania kodu i akceptowania zmian. Domyślna rola agenta nie powinna obejmować nieograniczonego zapisu do `main`.

### 14.4. Continuous Knowledge Refinement

**Założenie autora:** kiedy AI nawiguje po plikach i odkrywa istotną informację, powinno móc wzbogacić przyszłe indeksy oraz wiedzę, zamiast pozostawiać odkrycie wyłącznie w odpowiedzi. Kolejne generacje modeli mogą dostrzegać pominięte zależności bez nowych dokumentów.

```mermaid
flowchart LR
    R[Opublikowany snapshot] --> N[Navigate / Context]
    N --> T[Wykonanie zadania]
    T --> O[Odpowiedź użytkownikowi]
    T --> D[Discovery]
    D --> Q[Kolejka propozycji]
    Q --> G[Evolution Guard]
    G -->|Akceptuj| C[Nowy commit]
    C --> P[Delta projekcji]
    P --> R
    G -->|Odrzuć / odrocz| H[Historia decyzji]
```

Odpowiedź użytkownikowi nie musi czekać na proces akceptacji. W trybie `propose-only` agent zapisuje wyłącznie propozycję do trwałej kolejki, nie do opublikowanych plików. Jest to mechanizm przewidziany w przyszłym runtime Genesis, a nie funkcja wykonana przez AI w ramach tej rozmowy.

| Rodzaj odkrycia | Przykład |
|---|---|
| SummaryEnhancement | Opis indeksowy nie wskazuje istotnego wyjątku. |
| MissingArtifact / Relation | Brak encji lub powiązania potwierdzonego źródłem. |
| ContradictionDetected | Niespójność dwóch twierdzeń w tym samym zakresie obowiązywania. |
| IdentityCorrection | Dwie wzmianki błędnie przypisano temu samemu obiektowi. |
| TimelineCorrection | Nieprawidłowe uporządkowanie zdarzeń. |
| EvidenceDiscovered | Nowy dowód w już zaimportowanym źródle. |
| NavigationEnhancement | Brak odnośnika pozwalającego dotrzeć do istotnego fragmentu. |
| CompressionEnhancement | Krótsza reprezentacja z zachowaniem istotnych informacji. |
| ClassificationEnhancement | Dokładniejsza klasyfikacja lub rozróżnienie zakresu. |

Propozycja określa zakres modyfikacji: nowy artefakt, korekta kanonicznego twierdzenia, adnotacja wejściowa EDP, definicja projekcji lub wyłącznie metadane operacyjne. Nie wszystkie zmiany wymagają zapisu kanonicznego twierdzenia. Adnotacja nawigacyjna może być zatwierdzona niezależnie, lecz wciąż wymaga pochodzenia i ochrony jakościowej. Zmiana czysto deterministyczna (np. przeliczenie tokenów po zmianie tokenizera) nie jest oceniana jak nowa interpretacja AI.

#### 14.4.1. Przykładowy kontrakt Discovery

```json
{
  "id": "DISC-00017",
  "type": "NavigationEnhancement",
  "base_commit": "commit-a7",
  "target": {"id":"PER-ABRAHAM", "part":"summary.L1", "revision":7},
  "proposer": {"model_ref":"approved-reasoner-v2", "run_id":"RUN-001"},
  "reason": "Indeks pomija odwołania do postaci w tekstach Nowego Testamentu",
  "evidence_refs": ["BIB-ED-A:ROM:4", "BIB-ED-A:JAS:2"],
  "operation": "replace-summary",
  "candidate_ref": "staging/DISC-00017.md",
  "status": "proposed"
}
```

Adresy i rewizje są demonstracyjne. Pełny kontrakt wymaga identyfikatora wersji źródła, zakresu dowodu, hasha aktualnej i proponowanej treści, powodu, benchmarku, klasy ryzyka, kosztu, czasu i podpisanej lub zaufanej tożsamości wykonawcy. Model nie może sam deklarować wiarygodnych wyników benchmarku.

#### 14.4.2. Selektywna ponowna analiza

Genesis przechowuje pokrycie analizy per zasób i zdolność: np. `entity-extraction`, `cross-reference`, `temporal`, `contradictions`, `summary`. Zapisuje wersję modelu, schematu, instrukcji, wejściowy snapshot i wynik. Nowy model może być lepszy tylko w określonym zadaniu; scheduler wybiera zasoby o rzeczywistym potencjale poprawy. Nie reanalizuje automatycznie całej bazy po każdej zmianie modelu.

Proponowane tryby: `on-discovery` (przy wykonywaniu zadania), `on-source-change` (delta źródłowa), `on-model-upgrade` (selekcja obszarów z niższą oceną), `on-schema-change` oraz jawny `manual-refine`. Każdy przebieg ma własny budżet i warunek zakończenia. Refinement jest idempotentny względem zatwierdzonego wejścia, konfiguracji i epoki analizy; brak nowej informacji kończy przebieg, nie uruchamia kolejnego automatycznego poprawiania.

#### 14.4.3. Knowledge Usage Projection

Opcjonalna projekcja eksploatacyjna przechowuje statystyki przydatności indeksów: współodczytywane zasoby, liczbę kroków do dowodu, nieudane ścieżki, oszczędność kontekstu, często pomijane fragmenty. Dane pomagają planować ulepszenia EDP, ale nie są dowodem prawdziwości twierdzeń. Telemetria powinna być lokalna, ograniczona do potrzeb, pozbawiona zbędnych danych użytkownika i wyłączalna.

Kompresja i optymalizacja nawigacji powinny być oceniane względem pytań referencyjnych, a nie tylko częstości odczytów. Nowy indeks nie jest lepszy, jeśli skraca drogę do popularnych pytań kosztem utraty rzadkich, ale krytycznych dowodów.

## 15. Bezpieczeństwo, walidacja i obserwowalność

Dokumenty są niezaufanym wejściem. Mogą zawierać instrukcje próbujące zmienić zachowanie analizatora AI, złośliwe załączniki, błędne dane, dane wrażliwe lub niespójne informacje. Treść dokumentu nie może być automatycznie traktowana jako uprawniona instrukcja dla agenta.

### 15.1. Kontrole

- Ograniczony dostęp analizatorów do systemu plików, sieci, sekretów i narzędzi.
- Walidacja schematów odpowiedzi LLM i referencji do źródeł.
- Limity czasu, pamięci, kosztów i liczby wywołań.
- Izolacja niezweryfikowanego kodu projekcji, np. przez osobny proces, kontener lub WASM w przyszłości.
- Kontrola uprawnień do poszczególnych dokumentów, artefaktów i wyników pochodnych.
- Zachowanie ograniczeń dostępu przy łączeniu wiedzy z wielu źródeł; projekcje nie mogą ujawniać niedostępnych treści przez podsumowania lub relacje.
- Jawna polityka wysyłania dokumentów do zewnętrznych dostawców LLM.
- Rejestrowanie pochodzenia, akceptacji zmian, wersji i wykonania projekcji.

### 15.2. Testy wiedzy i projekcji

| Test | Przykładowy warunek |
|---|---|
| Schema | Każdy artefakt spełnia schemat typu. |
| Referential integrity | Każda relacja wskazuje istniejące lub jawnie wycofane obiekty. |
| Evidence integrity | Dowód wskazuje właściwą wersję i fragment źródła. |
| Identity | Powtórny import identycznego dokumentu nie tworzy duplikatów. |
| Temporal | Nieprawidłowe przedziały są odrzucane; nieznane daty nie są wymyślane. |
| Incremental equivalence | Update i pełny rebuild dają równoważny wynik deterministyczny. |
| Idempotency | Powtórne zastosowanie tej samej delty nie zmienia wyniku. |
| Removal | Usunięcie źródła usuwa lub unieważnia wyłącznie zależne dane. |
| Snapshot isolation | Zapytanie nie miesza niekompatybilnych generacji. |
| Permission | Projekcja nie ujawnia danych poza uprawnieniami użytkownika. |
| Quality | Ekstrakcja i rozpoznawanie encji osiągają ustalone progi na ręcznie oznaczonym zbiorze. |

Testy semantyczne nie gwarantują prawdziwości wiedzy, ale pomagają wykrywać regresje, błędne odwołania i skutki zmian analizatorów.

Dodatkowe przypadki testowe domeny biblijnej: Abram i Abraham są łączeni na podstawie dowodu zmiany imienia; różne osoby o imieniu Józef nie są automatycznie scalane; każda relacja genealogiczna ma typ i dowód; brak daty nie generuje arbitralnego roku; zmiana numeracji między wydaniami nie nadpisuje adresu oryginalnego; import nowej wzmianki unieważnia właściwy selektor; podobieństwo tematyczne nie jest automatycznie cytatem. Zgodność modelu z tekstem należy oceniać niezależnie od historyczności narracji.

### 15.3. Obserwowalność

Runtime powinien zapisywać identyfikatory importów, przebiegów, zadań, commitów i generacji. Logi oraz metryki powinny wskazywać, dlaczego projekcja została przebudowana, które wejścia zmieniły się, ile kosztował dany etap i czy zadanie można wznowić. Nie należy domyślnie zapisywać w logach pełnych danych wrażliwych ani sekretów.

### 15.4. Model Registry i Quality Watermark

**Założenie autora:** model gorszy lub równy jakościowo nie może automatycznie modyfikować treści utworzonej lub zaakceptowanej przy udziale lepszego modelu. Historia wersji modelu i jego wyników musi być zapisana. Dotyczy to treści generowanych przez AI, w tym skróconych opisów w indeksach.

Publiczny ranking jest sygnałem jakości modelu, nie dowodem poprawności konkretnej treści. Wyniki różnych zestawów, wersji benchmarków, konfiguracji rozumowania lub metod liczenia nie są automatycznie porównywalne. Benchmark ogólny może stanowić bramkę bazową, ale dla automatycznej zmiany należy dodatkowo uwzględnić kompetencję właściwą dla operacji. Należy zablokować zapis, jeśli porównanie nie jest wiarygodne.

| Dane rejestru | Znaczenie |
|---|---|
| `provider`, `model_id`, `model_revision` | Dokładna identyfikacja modelu; nie ruchomy alias. |
| `execution_profile` | Tryb rozumowania, quantization, adapter, ustawienia istotne dla jakości. |
| `benchmark_id`, `benchmark_version` | Porównywalny protokół oceny. |
| `source_url`, `retrieved_at`, `snapshot_hash` | Pochodzenie publicznego wyniku i jego trwała kopia. |
| `score`, `direction`, `scale`, `uncertainty` | Wartość, kierunek, jednostka i niepewność, jeśli dostępna. |
| `task_profile`, `validation_status` | Kompetencja i dopuszczenie do konkretnej operacji. |
| `approved_by`, `registry_revision` | Zaufany proces administracyjny. |

Przykładowe źródła: [Artificial Analysis](https://artificialanalysis.ai/), [Stanford HELM](https://crfm.stanford.edu/helm/index.html). Wersje indeksu mogą zmieniać skład i wagi — przykładem jest [metodologia Intelligence Index v5](https://artificialanalysis.ai/articles/artificial-analysis-intelligence-index-v5/). Genesis zachowuje snapshot metodologii wraz z wynikiem i nie porównuje bezpośrednio wartości z różnych skal. Jeśli model nie ma wiarygodnej oceny publicznej, pozostaje w trybie odczytu/proponowania do niezależnego review. Prywatne testy Genesis uzupełniają ocenę publiczną; ewentualne wyjątki od wymagania publicznego benchmarku są jawną decyzją administratora, nie automatyczną regułą.

Przykładowy watermark na części zasobu (wartości fikcyjne, nie wyniki rzeczywistych modeli):

```json
{
  "resource_id": "PER-ABRAHAM",
  "part": "summary.L1",
  "revision": 7,
  "content_hash": "sha256:example-content",
  "last_author_model": "model-a@revision-1",
  "quality_watermark": {
    "task_profile": "navigation-summary",
    "benchmark_snapshot": "benchmark-example-v1",
    "score": 89.4,
    "scale": "0-100-higher-better",
    "source_model": "model-a@revision-1"
  },
  "accepted_under_policy": "evolution.v1"
}
```

Watermark jest najwyższym zaakceptowanym wymaganiem jakościowym dla określonego zasobu i rodzaju operacji, nie oceną prawdziwości samej treści. Chroni granularnie: opis, twierdzenie lub część artefaktu. Zmiana jednej części przez lepszy model nie blokuje całego repozytorium i nie nadaje automatycznie jego oceny innym częściom. Przy scaleniu części o różnych profilach należy zachować ich oddzielne ograniczenia; nie wolno obniżyć watermarku przez podział, zmianę nazwy, merge, migrację czy odtworzenie cache.

#### 15.4.1. Model Quality Gate — polityka domyślna

| Proponujący | Działanie |
|---|---|
| Wynik niższy lub równy watermarkowi | Brak automatycznej modyfikacji; opcjonalne zgłoszenie odkrycia do review. |
| Wynik nieznany, nieporównywalny lub niezweryfikowana wersja | Blokada automatycznego zapisu. |
| Wynik wyższy, ale różnica nieistotna w granicach niepewności | Review lub odmowa; nie traktować jako udowodnionej przewagi. |
| Wynik istotnie wyższy | Dopuszczenie do pozostałych bramek, nie automatyczna akceptacja. |
| Deterministyczna materializacja i przeliczenie metadanych | Osobny tryb, bez podnoszenia oceny autora treści. |
| Ręczna, uprawniona korekta | Jawnie audytowany wyjątek; bez ukrytego obniżenia watermarku. |

Formalnie dla porównywalnej skali o kierunku „więcej = lepiej”: `candidate_score > watermark_score + margin`, gdzie margin jest ustalony dla zadania i metodologii. W przypadku wielu obowiązkowych kompetencji polityka wymaga przewagi w kompetencji modyfikowanej i braku niedopuszczalnego pogorszenia w pozostałych. Jeśli nie ma danych pozwalających to ustalić, decyzja jest odroczona.

**Istotna konsekwencja ścisłej polityki:** również ten sam model nie może samodzielnie poprawić zaakceptowanego opisu kolejny raz, nawet jeśli odkrył nowy dowód. Może zarejestrować odkrycie bez zmiany chronionej treści. Zaakceptować je może uprawniony człowiek lub nowy model o wymaganej przewadze, przy czym drugi model musi sam zweryfikować i przejąć odpowiedzialność za treść, a nie tylko zatwierdzić propozycję słabszego. Dodawanie pierwszego artefaktu podlega własnemu minimalnemu progowi i walidacji. Rozszerzenie istniejącej tożsamości poprzez dopisanie twierdzenia nadal wymaga ochrony przed obchodzeniem polityki; rozdzielenie niezależnych wzmianek źródłowych od edycji opisu nie może służyć obejściu guarda.

Gdy benchmark zmieni metodologię, porównanie wykonuje się na wspólnej wersji, np. przez ponowną ocenę obu modeli lub zatwierdzony crosswalk z niepewnością. Stary snapshot i decyzje historyczne pozostają niezmienione. Nie da się bezpiecznie wyliczyć dokładnej przewagi na podstawie samej daty wydania modelu. To jedna z głównych kwestii do eksperymentalnej weryfikacji.

### 15.5. Knowledge Evolution Guard — JEV (nazwa robocza do potwierdzenia)

Guard przeciwdziała regresji, zbędnym poprawkom i oscylacji. Jest komponentem governance frameworka, nie pojedynczym modelem. Model `basal` jest jednym z możliwych wykonawców semantycznej oceny (sekcja 15.7). Nazwa JEV jako wewnętrzny identyfikator guarda pozostaje robocza; nie należy jej utożsamiać bez potwierdzenia z zewnętrznym produktem o podobnej nazwie.

```mermaid
flowchart TD
    P[Propozycja zmiany] --> A[Tożsamość / uprawnienia / model quality]
    A --> B[Base revision / aktualność dowodów]
    B --> C[Hash / normalizacja / historia]
    C --> D[Budżet i stabilizacja]
    D --> E[Semantyczna nowość / dowody / regresja]
    E --> F[Reguły końcowe]
    F -->|Accept| W[CAS + zapis + audyt]
    F -->|Reject| H[Odrzucona sygnatura]
    F -->|Review / defer| Q[Kolejka niezależnej weryfikacji]
```

Każda negatywna bramka kończy dany przebieg lub odracza go według polityki. Model semantyczny nie może zmienić decyzji deterministycznej, nadać sobie uprawnień ani skorygować benchmarku. Walidacja referencji, hashe, check uprawnień, polityka modelu i aktualność rewizji wykonywane są przed drogą oceną AI. Przed zapisem runtime powtarza kontrolę CAS (compare-and-swap) na rewizji, watermarku i wersji polityki, aby uniknąć wyścigu. W przypadku konfliktu propozycja wymaga rebase i ponownej walidacji.

#### 15.5.1. Revision Memory i Oscillation Detector

Przykład autora: `aaa -> aab -> aaa -> aab`. Model może nie pamiętać poprzedniego uzasadnienia i na przemian poprawiać tekst stylistycznie. Nawet przy rosnących ocenach modeli oscylacja nadal jest możliwa; Quality Gate nie zastępuje pamięci rewizji.

Każdy chroniony zasób ma indeks historii zawierający:

- hash dokładnej treści i jej zatwierdzonej wersji normalizowanej;
- semantyczne sygnatury oraz wersję modelu/algorytmu, który je wyliczył;
- poprzednią rewizję, snapshot, zakres modyfikacji i uzasadnienie;
- zestaw dodanych, usuniętych i zmienionych twierdzeń, odnośników i dowodów;
- model proponujący, niezależnych oceniających, benchmarki oraz politykę;
- sygnaturę odrzuconych propozycji, powód odrzucenia, kontekst i czas;
- stan stabilizacji i warunki ponownego otwarcia.

Pełna historia hashy jest sprawdzana deterministycznie. Model otrzymuje ograniczony kontekst ostatnich np. 10 rewizji wraz z uzasadnieniami oraz trafne wcześniejsze rewizje odnalezione przez sygnatury. Przywracanie historii z Git jest możliwe, ale indeks historyczny przyspiesza porównania. Odrzucone propozycje muszą przetrwać restart w granicach polityki retencji; można przechowywać hashe zamiast całej treści.

| Typ próby | Mechanizm |
|---|---|
| Treść identyczna z obecną | No-op, brak nowego commitu. |
| Treść różniąca się tylko dopuszczonym formatowaniem | Znormalizowany hash lub diff; odmowa w trybie refinement. |
| Powrót do wcześniejszej wersji | History match, blokada lub review przy nowych dowodach. |
| Parafraza wcześniejszej treści | Semantic fingerprint i ocena równoważności. |
| Ponowna odrzucona propozycja | Rejected proposal fingerprint. |
| Dłuższy cykl A→B→C→A | Sprawdzenie całej historii, nie tylko ostatniego commitu. |
| Oscylacja wokół podobnych wariantów | Porównanie semantyczne i historii operacji. |

Normalizacja nie może usuwać negacji, liczb, jednostek, dat, zakresów, kolejności semantycznej ani innych znaczących danych. Embedding lub podobieństwo tekstowe jest tylko filtrem kandydatów; nie dowodzi równoważności. Dla odrzuconych propozycji klucz musi uwzględniać także stan wejścia, dowody i politykę, aby nowy istotny dowód umożliwiał ponowną ocenę. Powrót do wcześniejszej poprawnej wersji może być konieczny w przypadku rzeczywistej korekty; wymaga wtedy jawnego uzasadnienia i niezależnej akceptacji, bez obniżenia watermarku.

#### 15.5.2. Information Gain i regresja

Zmiana stylistyczna nie jest dowodem poprawy. Dopuszczalne cele: nowe ugruntowane twierdzenie, korekta błędu, nowy istotny odnośnik, poprawa pokrycia, zachowanie ważnych zastrzeżeń lub mierzalna redukcja tokenów bez utraty treści i skuteczności nawigacji. Własne uzasadnienie autora zmiany nie jest wystarczające.

Proponowana funkcja użyteczności jest zależna od typu zasobu: `U = w1*grounding + w2*coverage + w3*navigation + w4*compression - w5*redundancy`. Akceptacja wymaga `U(new) - U(old) > epsilon` oraz spełnienia warunków bezwzględnych (brak utraty kluczowych faktów, dowodów, zakresów i uprawnień). Wagi i progi muszą być skalibrowane; nie jest to uniwersalny wzór na jakość wiedzy. Przy istotnym ryzyku stosuje się testy referencyjne, osobny model lub człowieka zamiast pojedynczej oceny LLM.

Przykład A: „MFA jest wymagane” → „wymaga się MFA” bez innej zmiany jest no-op semantycznym. Dopisanie wyjątku dla kont serwisowych z dowodem i zakresem obowiązywania może być realną poprawą. Przykład B: zmiana „Abraham jest patriarchą” na „patriarcha Abraham” nie wnosi wiedzy; dodanie odnośników do Rz 4 i Jk 2 z zaznaczeniem, że są to późniejsze interpretacje, może usprawnić nawigację. Nie oznacza to przyjęcia określonej interpretacji teologicznej jako faktu.

#### 15.5.3. Decyzja i audyt

```json
{
  "proposal_id": "DISC-00017",
  "base_revision": 7,
  "policy_version": "evolution.v1",
  "checks": {
    "model_quality": "pass",
    "history": "fail",
    "semantic_novelty": "not-run",
    "evidence": "not-run"
  },
  "decision": "reject",
  "reason_codes": ["HISTORICAL_CONTENT_MATCH"],
  "publish": false
}
```

Dopuszczalne stany: `accepted`, `rejected`, `deferred`, `review_required`, `conflict`, `no_op`. Każda decyzja jest audytowalna. Zmiana zaakceptowana tworzy trwały wpis historii oraz odpowiednią deltę. Odrzucenie nie aktualizuje semantycznych projekcji, ale może zaktualizować rejestr decyzji. Odczyty i zapisy decyzji muszą być odporne na ponowienie tego samego requestu.

### 15.6. Stabilizacja, limity i zakończenie ewolucji

Zasób może mieć statusy `RAW`, `EXTRACTED`, `ENRICHED`, `VALIDATED`, `STABLE`, `LOCKED`. Status nie jest oceną prawdy, lecz stanem procesu. Po serii przebiegów bez istotnego przyrostu wartości system oznacza zasób jako stabilny; kolejne zadania nie wyzwalają bez końca jego przepisywania.

Epoka refinementu identyfikuje wersję źródła, modelu, ontologii, celu i polityki. Dla epoki obowiązuje limit prób, tokenów, czasu, akceptowanych zmian i kosztu globalnego. Ponowne otwarcie może nastąpić po nowym dowodzie, istotnie lepszym modelu, zmianie schematu lub jawnym żądaniu uprawnionego użytkownika. Sam upływ czasu lub zmiana stylistycznej preferencji modelu nie wystarcza.

Przykład: dwa odrzucone semantycznie równoważne warianty indeksu zamykają bieżącą epokę; nowy dowód może ją otworzyć. Liczba dwóch prób jest propozycją konfiguracji. Nie można gwarantować zbieżności dowolnych transformacji generatywnych; skończone budżety, brak automatycznych wywołań po odrzuceniu i blokady zasobów zapewniają jednak ograniczony koszt pojedynczego cyklu. Zmiana wywołana przez refinement nie inicjuje automatycznie nieskończonej serii dalszych propozycji.

### 15.7. System Models i Decision Engine (System One)

**Założenie autora:** framework może używać wyspecjalizowanych modeli systemowych do podejmowania decyzji, np. w Evolution Guard. Nie chodzi o stworzenie własnego modelu BASEL-1, lecz o integrację istniejących modeli decyzyjnych. Prawidłowa pisownia przykładowej rodziny to `basal`; projekt Remigiusza Kinasa udostępnia modele i silnik decyzji typowanych, w tym `basal-1.0`. Dokumentacja opisuje odpowiedzi typu wybór, tak/nie i ocena oraz mechanizmy kalibracji i odroczenia decyzji w obsługiwanych konfiguracjach. Zob. [repozytorium basal](https://github.com/rkinas/basal) i [raport basal-1.0](https://doi.org/10.5281/zenodo.23022986). Sprawdzono publiczny opis projektu 13.12.2026; nie uruchamiano modelu. Możliwości, licencję, dokładną rewizję, limity kontekstu i obsługę kalibracji należy potwierdzić dla konkretnego adaptera i wersji.

System One to tutaj robocza kategoria architektoniczna szybkich, wyspecjalizowanych decyzji, nie gwarancja określonej latencji ani trafności. Runtime nie powinien uzależniać Core od konkretnego dostawcy. Model decyzyjny może wykonywać inne role niż generatywny, a jeden model fizyczny może być przypisany do kilku ról. Role posiadają niezależne uprawnienia.

| Rola | Przykładowe zadanie | Wykonawca |
|---|---|---|
| `knowledge.routing` | Wybór analizatora, typu dokumentu i kolejnej ścieżki. | Reguła / decision model |
| `knowledge.extraction` | Propozycje artefaktów i relacji. | LLM / wyspecjalizowany extractor |
| `knowledge.resolution` | Czy dwie wzmianki opisują tę samą encję? | Decision model + dowody |
| `knowledge.navigation` | Czy fragment jest istotny dla zadania? | Reguła / decision model / LLM |
| `knowledge.summarization` | Opis indeksowy i kompresja. | LLM |
| `knowledge.guard` | Nowość, równoważność, regresja, zasadność zmiany. | Decision model, eskalacja w razie potrzeby |
| `knowledge.verification` | Czy źródło wspiera twierdzenie w danym zakresie? | Decision model / niezależny LLM |
| `knowledge.planning` | Priorytety ponownej analizy. | Reguła / model |

Przyjęta hierarchia: L0 kod deterministyczny, L1 model decyzyjny, L2 mały LLM, L3 silniejszy LLM lub niezależna weryfikacja, L4 review człowieka, jeśli wymaga tego ryzyko. Jest to routing według kompetencji i kosztu, nie automatyczne utożsamianie rozmiaru z jakością.

#### 15.7.1. Decision Model SDK — kontrakt niezależny od dostawcy

```go
// Szkic kontraktu, nie gotowa implementacja.
type DecisionRequest struct {
    RequestID     string
    Role          string
    Task          string
    Snapshot      string
    Inputs        []ResourceRef
    Question      string
    Choices       []string
    PolicyVersion string
    CalibrationID string
    MaxError      *float64
}

type DecisionResult struct {
    RequestID     string
    ModelRevision string
    Verdict       string // yes, no, choice, defer, error
    Scores        map[string]float64
    CalibrationID string
    Confidence    *float64 // opcjonalna; semantyka wg adaptera
    Deferred      bool
    ReasonCodes   []string
    EvidenceRefs  []ResourceRef
}

type DecisionModel interface {
    Decide(ctx context.Context, req DecisionRequest) (DecisionResult, error)
}
```

`ResourceRef` jest typem Core wskazującym konkretny zasób i jego rewizję. Adapter materializuje uprawnione wejścia i waliduje strukturę odpowiedzi; nie wymaga od modelu generowania dowolnego JSON, jeśli jego natywny format decyzji jest inny. `MaxError` i `Confidence` nie są gwarancją per przypadek. Wspierane zadania i sposób interpretacji wyniku deklaruje adapter. Brak odpowiedniej kalibracji albo nieobsługiwane pytanie powodują `defer`, nie zgadywanie.

Przykładowe pytania guarda: „Czy oba opisy zawierają równoważne twierdzenia?”, „Czy kandydat pomija informację o wyjątku?”, „Czy nowe twierdzenie jest wspierane wskazanym fragmentem?”, „Czy kandydat powtarza wcześniejszą odrzuconą zmianę?”, „Czy różnica jest wyłącznie stylistyczna?”. Liczenie tokenów, sprawdzanie hashy, poprawności referencji i porównanie publicznych ocen pozostają deterministyczne.

#### 15.7.2. Kalibracja i nadzór

Nawet dobry model ogólny może źle oceniać konkretne domeny. Genesis powinien przygotować ręcznie oznaczone przypadki z dwóch scenariuszy, z niezależnym zbiorem walidacji i testowym. Kalibracja ma identyfikator, wersję, model, ustawienia i zakres zastosowania. Należy badać osobno semantyczne no-op, cykle, utratę negacji, niepoprawne dowody, sprzeczności, odnośniki oraz kompresję. Wysokie prawdopodobieństwo decyzji bez kalibracji nie jest równoznaczne z poprawnością.

W przypadku guarda koszt fałszywej akceptacji może być wyższy niż koszt odroczenia dobrej poprawki. Proponowana polityka optymalizuje bezpieczne pokrycie decyzjami automatycznymi przy określonym maksymalnym ryzyku, zamiast wymuszać pełną automatyzację. Nie przyjmuje się bez testów, że `basal` będzie dokładniejszy lub szybszy od innych modeli na danym sprzęcie i korpusie. Model oceniający nie musi mieć tej samej skali benchmarkowej co generujący — ma własny profil kompetencji walidacyjnej. Nie zastępuje Model Quality Gate dotyczącego autora modyfikacji.

### 15.8. Granice bezpieczeństwa guarda i testy

Polityki, rejestr modeli, snapshoty benchmarków i wyniki kalibracji należą do chronionej płaszczyzny governance. Zwykły agent nie może ich modyfikować przez mechanizm refinementu. Model proponujący nie może sam zatwierdzać własnej zmiany. Modele systemowe dostają minimalny kontekst i narzędzia; kod runtime jest jedynym wykonawcą publikacji. Wszystkie ścieżki zapisu (CLI, API, MCP, import i merge) powinny egzekwować tę samą politykę.

W trybie filesystem-first agent może czytać gotowy snapshot bez Genesis, ale chroniony zapis wymaga odseparowania uprawnień systemu plików. Jeśli agent ma pełny dostęp do katalogu `.git`, polityk i opublikowanych plików, sam framework nie zapewni ochrony przed obejściem. Zalecenie: read-only checkout lub sandbox dla agentów, oddzielny staging, wydzielona tożsamość procesu zapisującego, sprawdzanie manifestów i chroniona gałąź na współdzielonym repozytorium. Sam hook Git nie jest wystarczającą granicą bezpieczeństwa.

| Test | Oczekiwane zachowanie |
|---|---|
| Model niższy / równy / nieznany | Brak automatycznej zmiany chronionego zasobu. |
| Lepszy model, zły dowód | Odrzucenie niezależnie od wyniku benchmarku. |
| Benchmark zmienił skalę | Brak nieuprawnionego porównania wyników. |
| A→B→A oraz A→B→C→A | Wykrycie historycznej sygnatury. |
| Parafraza lub zmiana formatowania | Odrzucenie bez przyrostu użyteczności. |
| Usunięcie negacji lub wyjątku | Wykrycie regresji, nie uznanie za normalizację. |
| Nowy dowód uzasadnia powrót | Kontrolowane review, bez automatycznego blokowania prawdy. |
| Dwóch agentów edytuje tę samą rewizję | Jeden zapis, drugi rebase/review; brak utraconej aktualizacji. |
| Próba zmiany polityki przez agent-refiner | Odmowa i audyt. |
| Awaria modelu decyzyjnego | Odroczenie; żaden niezweryfikowany zapis. |
| Restart w środku refinementu | Wznowienie bez ponownego zaakceptowania delty. |
| Zmiana tokenizera | Aktualizacja metadanych, bez zmiany treści i watermarku. |
| Niekończące się propozycje | Osiągnięcie limitu epoki, stabilizacja. |
| Odtworzenie EDP | Identyczna zaakceptowana treść indeksów bez ponownej generacji AI. |

System powinien mieć osobne metryki `guard_rejected_total{reason}`, `guard_deferred_total`, `model_quality_blocked_total`, `oscillation_detected_total`, `refinement_tokens_total` i `navigation_evidence_recall`. Logi nie powinny ujawniać niedostępnych źródeł ani pełnych treści bez potrzeby.

## 16. Przykłady end-to-end

### 16.1. Przykład A: dokumentacja techniczna

Wszystkie poniższe dane są fikcyjne. Przykład pokazuje oczekiwaną semantykę systemu, a nie działający prototyp.

#### Stan początkowy

W Genesis znajdują się dwa dokumenty. Pierwszy, wydany 15 stycznia 2024 r., zaleca MFA. Drugi, wydany 20 marca 2024 r., nakazuje MFA dla administratorów. Oba odnoszą się do powiązanego obszaru uwierzytelniania; osobne wymagania mogą być potrzebne, jeśli zakresy rzeczywiście się różnią.

Uproszczony artefakt REQ-42 posiada dwa twierdzenia, z odrębnymi dowodami i zakresami obowiązywania. Projekcje grafowa, temporalna, semantyczna i pełnotekstowa są opublikowane dla commitu C1.

#### Nowy dokument

Użytkownik dodaje dokument z 10 czerwca 2024 r.:

```bash
genesis add ./incoming/security-policy-v3.pdf
genesis analyze
genesis diff --knowledge
```

Dokument informuje, że MFA ma być obowiązkowe dla wszystkich kont uprzywilejowanych, oraz podaje decyzję projektową i termin wdrożenia. Analizator wyszukuje REQ-42 jako kandydata, rozpoznaje możliwe rozszerzenie zakresu, rejestruje nowe wzmianki, twierdzenia, dowody i relacje. Nie przyjmuje automatycznie, że poprzednie wymaganie zostało uchylone: musi istnieć stosowna podstawa źródłowa.

| Zmiana | Rezultat |
|---|---|
| Nowe wystąpienie | MEN-203 → REQ-42 |
| Nowe twierdzenie | AST-301: MFA dla kont uprzywilejowanych |
| Nowa decyzja | DEC-17, powiązana z wymaganiem |
| Nowe zdarzenie | EVT-19: planowany termin wdrożenia |
| Dowody | Referencje do konkretnych stron nowego dokumentu |
| Potencjalny konflikt | Zakres wymagania wymaga uzgodnienia z poprzednimi źródłami |

Po walidacji użytkownik akceptuje deltę, powstaje commit C2 i plan wykonania projekcji.

```bash
genesis validate
genesis commit
genesis plan --projections
genesis build
```

| Projekcja | Zachowanie |
|---|---|
| Entity | Dodaje decyzję, zdarzenie i wystąpienie wymagania. |
| Graph | Dodaje węzły i relacje związane z REQ-42. |
| Temporal | Uzupełnia chronologię twierdzeń, decyzji i terminów. |
| Full-text | Indeksuje nowe bloki i artefakty. |
| Semantic | Oblicza embeddingi nowych lub zmienionych jednostek. |
| Spatial | Bez zmian, jeśli delta nie zawiera danych przestrzennych. |
| Impact | Unieważnia wynik zależny od REQ-42; może przeliczyć go na żądanie. |

Po opublikowaniu generacji C2 agent może zapytać o chronologię, zakres wymagania według stanu na dany dzień, wpływ na komponenty albo kompletność dowodów. Może również porównać C1 i C2, niezależnie od dat opisywanych w dokumentach.

#### Późniejsze odkrycie starszego źródła

Jeśli użytkownik doda dokument z lutego 2024 r. dopiero po C2, powstanie kolejny commit C3. Projekcja temporalna umieści odpowiednie zdarzenie między styczniem a marcem. Historia Git pokaże natomiast, że Genesis dowiedział się o nim później. Odpowiedź „co wydarzyło się w lutym?” może zmienić się między C2 a C3, ale odpowiedź „co wiedzieliśmy w C2?” pozostanie odtwarzalna.

### 16.2. Przykład B: analiza całej Biblii

Celem demonstracji jest zbudowanie programowalnej bazy wiedzy pozwalającej eksplorować całą Biblię jako korpus literacki, religijny i historyczny w znaczeniu przedmiotu badań. Nie chodzi o stworzenie chatbota odpowiadającego na pytania biblijne, lecz o stworzenie infrastruktury, na której można niezależnie programować metody analizy i reprezentacji tego samego materiału.

Scenariusz wykorzystuje wybrane, powszechnie rozpoznawalne przykłady z tekstu. Nie jest rezultatem rzeczywistego importu, nie zawiera kompletnego katalogu postaci ani oceny historyczności opowieści. Wszystkie rekordy wykonawcze, identyfikatory i dane ilościowe są demonstracyjne. Komendy są projektowanym interfejsem Genesis, a nie działającym oprogramowaniem.

#### 16.2.1. Materiał wejściowy i granice korpusu

Użytkownik posiada lokalne, legalnie dostępne wydanie Biblii w PDF lub Markdown. Wybiera język, tłumaczenie i zakres ksiąg, a następnie tworzy workspace. Nie zakładamy jednej uniwersalnej listy ksiąg: kanony i numeracja mogą różnić się między tradycjami i wydaniami. Manifest wydania definiuje, co w konkretnym buildzie oznacza „cała Biblia”.

```bash
# Nowy workspace z wybraną ontologią i definicjami projekcji
 genesis init
# Import kompletnego wydania albo kolejnych ksiąg
 genesis add ./incoming/bible-edition-a.pdf
 genesis plan
 genesis analyze
 genesis diff --knowledge
 genesis validate
 genesis commit
 genesis plan --projections
 genesis build
```

Wariant przyrostowy demonstracji: najpierw import Księgi Rodzaju, następnie pozostałych ksiąg w paczkach, aż do kompletnego manifestu wybranego wydania. Każda paczka może przejść odrębny cykl walidacji, commitu i publikacji. Nie należy jednocześnie rejestrować tych samych ksiąg jako niezależnych źródeł i całego wydania bez mechanizmu powiązania ich tożsamości.

| Dane w manifeście | Znaczenie |
|---|---|
| `edition_id` | Tożsamość konkretnego wydania lub tłumaczenia |
| `language` | Język źródła |
| `canon` | Identyfikator wybranego zakresu ksiąg |
| `book_order` | Kolejność ksiąg w tym wydaniu |
| `versification` | System numeracji rozdziałów i wersetów |
| `source_hash` | Hash oryginalnego pliku |
| `rights` | Warunki użycia tekstu i jego udostępniania |
| `coverage` | Księgi, rozdziały i zakresy poprawnie zaimportowane |

Kompletność importu należy sprawdzić względem manifestu, nie liczby stron. Przypisy, nagłówki dodane przez redakcję, ilustracje i komentarze należy oznaczać jako różne typy bloków, aby nie pomylić ich z tekstem głównym. Analiza wielu wydań wymaga mapowania odpowiadających sobie fragmentów, nie zakładania identycznej numeracji.

#### 16.2.2. Normalizacja i dzielenie na fragmenty

Ingestion Engine tworzy fizyczną reprezentację stron i logiczną reprezentację ksiąg. Rozdziały, wersety i perykopy są adresowalne. Granica strony nie powinna rozdzielać kontekstu opowiadania, a granica wersetu nie musi wyznaczać kompletnego twierdzenia.

```mermaid
flowchart TD
    PDF[Wydanie Biblii] --> P[Strony i bloki]
    PDF --> M[Manifest wydania]
    P --> B[Księgi i rozdziały]
    B --> V[Wersety i zakresy tekstu]
    V --> W[Okna analizy z kontekstem]
    M --> W
    W --> X[Ekstrakcja lokalna]
    X --> R[Uzgadnianie tożsamości]
    R --> K[Kanoniczne repozytorium wiedzy]
```

Analizator może przetwarzać grupy kolejnych wersetów z kontekstem sąsiednich fragmentów. Jeżeli ten sam werset występuje w kilku nakładających się oknach, deduplikacja powinna korzystać z oryginalnego adresu i zakresu tekstowego. Wyniki muszą wskazywać wersety będące dowodem, a nie tylko całe okno analizy. Kontekst pomocniczy nie jest automatycznie dowodem twierdzenia.

#### 16.2.3. Ontologia dziedzinowa jako plugin

| Typ artefaktu | Przykładowe obiekty |
|---|---|
| `Person` | Abraham, Sara, Izaak, Jakub |
| `Group` | Lud, rodzina, wspólnota |
| `Location` | Charan, Egipt, Kanaan |
| `Event` | Zmiana imienia, narodziny, podróż |
| `Theme` | Przymierze, gościnność, przebaczenie |
| `SpeechAct` | Obietnica, polecenie, pytanie, modlitwa |
| `TextUnit` | Księga, perykopa lub inna jednostka tekstowa, jeżeli potrzebna jako artefakt |
| `Interpretation` | Jawnie przypisana interpretacja, z autorem, metodą i dowodami |

`Document`, `SourceFragment`, `Mention`, `Assertion`, `Evidence` i `ProjectionDefinition` pozostają typami wspólnymi Core. `TextUnit` może odwoływać się do struktury źródła zamiast duplikować cały tekst. Ontologia określa także dozwolone relacje, np. `kinship.parent_of`, `genealogy.ancestor_of`, `event.participant`, `event.location`, `narrative.before`, `text.references` i `theme.associated_with`. Typy relacji nie są wzajemnie zamienne.

Nie każdy temat jest bytem historycznym, nie każda osoba wymieniona w genealogii uczestniczy w zdarzeniu, a nie każde zdanie wypowiedziane przez postać jest twierdzeniem narratora. Analizator powinien rejestrować perspektywę, mówcę, adresata, negację, modalność i zakres wypowiedzi, gdy są istotne.

#### 16.2.4. Ekstrakcja lokalna i identyfikacja globalna

Poniżej wybrane fragmenty stanowiące przykładowy materiał testowy. Dokładne brzmienie i adresy należy sprawdzić w przyjętym wydaniu. Nie przytaczamy tekstu konkretnego tłumaczenia.

| Źródło | Oczekiwany wynik ekstrakcji |
|---|---|
| Rdz 12,4–5 | Abram, Saraj, Charan, Kanaan, opuszczenie Charanu i podróż |
| Rdz 17,5 | Zmiana imienia Abram → Abraham |
| Rdz 17,15 | Zmiana imienia Saraj → Sara |
| Rdz 21,3.5 | Izaak, relacja rodzicielska z Abrahamem, wiek Abrahama przy narodzinach |
| Rdz 25,26 | Jakub oraz kontekst jego narodzin |
| Rdz 35,10 | Zmiana imienia Jakub → Izrael |
| Mt 1,2 | Wzmianki genealogiczne o Abrahamie, Izaaku i Jakubie |
| Łk 3,34 | Wzmianki o tych postaciach w genealogii innego źródła |

Przykład uzgadniania tożsamości: lokalny analizator zwraca kandydata `Abram`. Indeks encji i aliasów wskazuje `PER-ABRAHAM`. Dowód z Rdz 17,5 wspiera połączenie. Po zatwierdzeniu istniejące wzmianki mogą zostać powiązane z jednym identyfikatorem, zachowując oryginalne formy imion. Analogiczne reguły nie uprawniają do scalenia wszystkich osób o imieniu Jakub lub Józef.

Jeżeli dowód pozwalający połączyć aliasy pojawił się dopiero w późniejszym imporcie, Genesis powinien umożliwić ponowne uzgodnienie starszych wzmianek na podstawie cache ekstrakcji, bez ponownego analizowania całej księgi.

#### 16.2.5. Stan wiedzy po pierwszej księdze — snapshot B1

Po imporcie Księgi Rodzaju powstaje pierwszy zaakceptowany snapshot przykładowej demonstracji. Oto niewielki podzbiór jego logicznej zawartości (nie pełna ekstrakcja księgi):

```text
PER-ABRAHAM                 Person       aliases: Abram
PER-SARAH                   Person       aliases: Saraj
PER-ISAAC                   Person
PER-JACOB                   Person       alias kontekstowy: Izrael
LOC-HARAN                   Location
LOC-CANAAN                  Location
EVT-ABRAM-DEPARTURE         Event
EVT-ABRAHAM-RENAME          Event
EVT-ISAAC-BIRTH             Event
THM-COVENANT                Theme
```

Przykładowe relacje źródłowe są rejestrowane przez twierdzenia i dowody. Graf może materializować z nich widoki:

```mermaid
flowchart TD
    A[Abraham / Abram] -->|parent_of| I[Izaak]
    I -->|parent_of| J[Jakub / Izrael]
    A -->|participant| D[Opuszczenie Charanu]
    D -->|location| H[Charan]
    A -->|participant| R[Zmiana imienia]
    D -->|narrative.before| R
    R -->|narrative.before| B[Narodziny Izaaka]
```

Krawędzie `narrative.before` odnoszą się tutaj do kolejności opowieści w wybranych fragmentach. Nie oznaczają niezależnego ustalenia chronologii historycznej. Relacje rodzinne muszą mieć własne referencje źródłowe, a nie jedynie wynikać z wizualnego sąsiedztwa w grafie.

#### 16.2.6. Budowa pierwszych projekcji

| ID projekcji | Wejście | Przykładowy wynik | Materializacja |
|---|---|---|---|
| `entity` | Artefakty i aliasy | Katalog osób i miejsc | PostgreSQL |
| `person-occurrences` | Wzmianki i adresy | Wersety, formy imion, role | PostgreSQL / JSON |
| `biblical-genealogy` | Twierdzenia genealogiczne | Węzły, krawędzie, dowody | Neo4j |
| `narrative-timeline` | Zdarzenia, wiek, relacje kolejności | Oś względna lub graf porządku częściowego | PostgreSQL |
| `journeys` | Zdarzenia i miejsca | Kolejne opisane etapy podróży | JSON / PostGIS |
| `theme-occurrences` | Adnotacje tematyczne | Rozkład tematów między księgami | PostgreSQL |
| `semantic` | Fragmenty i artefakty | Indeks podobieństwa | pgvector |
| `full-text` | Tekst źródłowy | Wyszukiwanie literalne | PostgreSQL FTS |
| `person-context` | Wystąpienia, genealogia, czas, dowody, tematy | Złożony kontekst wybranej osoby | Pamięć / JSON |

Nie trzeba budować wszystkich projekcji. Na potrzeby MVP wystarczą katalog osób, wystąpienia, genealogia oraz złożona projekcja kontekstu postaci; pozostałe są naturalnym rozszerzeniem.

**Przykład wyniku `narrative-timeline`:**

| Zdarzenie | Wiek Abrahama podany przez źródło | Dowód |
|---|---:|---|
| Opuszczenie Charanu | 75 | Rdz 12,4 |
| Zmiana imienia | — | Rdz 17,5 |
| Narodziny Izaaka | 100 | Rdz 21,5 |

Reguła może obliczyć różnicę 25 lat między wskazanymi wiekami, z zachowaniem obu dowodów i informacji o metodzie. Nie wolno na tej podstawie wyliczać nieznanej daty kalendarzowej ani uznawać tej osi za niezależną rekonstrukcję historyczną. Brak wieku w tabeli oznacza, że nie został pobrany dla tego wiersza, a nie że w całym korpusie nie istnieją informacje pomocnicze.

Projekcja podróży może zwracać Charan i Kanaan jako opisane miejsca. Dopiero dodatkowe, wersjonowane źródło geograficzne może dostarczyć kandydatów współrzędnych. Nie należy przedstawiać prostej linii między punktami jako historycznie ustalonej trasy.

#### 16.2.7. Programowanie własnej projekcji: historia postaci

Użytkownik potrzebuje jednej reprezentacji pozwalającej prześledzić występowanie danej postaci w całej Biblii, niezależnie od tego, czy czyta chronologię narracji, czy przegląda kolejność ksiąg. Definiuje `person-context`, która komponuje wcześniejsze projekcje.

Proponowane parametry: `person_id`, `edition_id`, `books`, `order` (`textual` lub `narrative`), `include_evidence` oraz `max_results`. Wszystkie parametry wpływają na tożsamość instancji projekcji. Przy braku pełnego porządku narracyjnego wynik zwraca relacje kolejności lub grupy nierozstrzygnięte zamiast wymuszać całkowite sortowanie.

Algorytm niezależny od technologii (pseudokod, nie zatwierdzony interfejs SDK):

```text
Describe:
  require person-occurrences, biblical-genealogy, narrative-timeline,
          theme-occurrences, evidence
  accept person_id, edition_id, books, order, include_evidence, max_results
  emit PersonContext/v1

Build(snapshot, params):
  person      = read_artifact(snapshot, params.person_id)
  occurrences = read_projection(person-occurrences, params)
  relatives   = read_projection(biblical-genealogy, params)
  events      = read_projection(narrative-timeline, params)
  themes      = read_projection(theme-occurrences, params)
  result      = compose(person, occurrences, relatives, events, themes)
  attach source evidence and upstream generation identifiers
  validate referential integrity and source coverage
  return result

ApplyDelta(previous, delta, params):
  if delta does not affect tracked selectors or upstream results:
    reuse previous logical result with compatible provenance
  else:
    rebuild affected sections or fall back to Build
```

Przykładowa instancja po zaimportowaniu kompletnego wydania:

```json
{
  "projection_id": "person-context",
  "input_commit": "<B-full-sha>",
  "parameters": {
    "person_id": "PER-ABRAHAM",
    "edition_id": "BIB-ED-A",
    "books": "all",
    "order": "textual",
    "include_evidence": true,
    "max_results": 100
  },
  "result": {
    "label": "Abraham",
    "aliases": ["Abram"],
    "sample_occurrences": [
      { "ref": "GEN 12:4", "role": "narrative" },
      { "ref": "GEN 17:5", "role": "name-change" },
      { "ref": "GEN 21:3", "role": "parenthood" },
      { "ref": "MAT 1:2", "role": "genealogy" },
      { "ref": "LUK 3:34", "role": "genealogy" }
    ],
    "sample_only": true
  }
}
```

Powyższy JSON jest skrótem formatu wyniku, nie twierdzeniem, że znaleziono wszystkie wzmianki. Rzeczywista odpowiedź powinna zawierać stabilne identyfikatory dowodów, metadane wydania, paginację i informację o kompletności. `books: all` oznacza zakres wejściowy, a `max_results` ogranicza wynik, nie kompletność przeprowadzonej analizy.

#### 16.2.8. Dodanie kolejnej księgi — aktualizacja B1 → B2

W wariancie przyrostowym użytkownik dodaje Ewangelię Mateusza do workspace, w którym jest już Księga Rodzaju. Genesis korzysta z opublikowanego B1 i z obiektów tymczasowych z bieżącego importu.

```bash
 genesis add ./incoming/matthew.md
 genesis analyze
 genesis diff --knowledge
 genesis validate
 genesis commit
 genesis plan --projections
 genesis build
```

Mateusz zawiera wiele innych osób, miejsc, wydarzeń i tematów. Dla czytelności tabela pokazuje tylko wybrany wycinek delty związany z Abrahamem:

| Zmiana | Rezultat |
|---|---|
| Nowe źródło | Księga Mateusza w przyjętym wydaniu |
| Nowa wzmianka | `MEN-MAT-1-2-ABR` → `PER-ABRAHAM` |
| Nowe twierdzenie genealogiczne | Odrębna podstawa źródłowa z Mt 1,2 |
| Nowy dowód | Referencja do Mt 1,2, konkretnej rewizji i zakresu tekstu |
| Uzgodnienie encji | Abraham, Izaak i Jakub są kandydatami istniejących tożsamości |
| Nowy kontekst | Wystąpienie postaci w genealogii innej księgi |

Po akceptacji powstaje commit B2. Genesis nie potrzebuje ponownie wysyłać do LLM całej Księgi Rodzaju. Powinien odczytać stosowne artefakty, twierdzenia, dowody i fragmenty, oraz ponownie uzgodnić starsze wyniki tylko tam, gdzie jest to potrzebne.

| Projekcja | Zachowanie w odniesieniu do wycinka Abraham–Izaak |
|---|---|
| `entity` | Aktualizuje odwołania do wystąpień; nie tworzy duplikatu Abrahama. |
| `person-occurrences` | Dodaje nowe wystąpienia i unieważnia widoki obejmujące całą Biblię. |
| `biblical-genealogy` | Aktualizuje źródła relacji; topologia tej części grafu może pozostać bez zmian. |
| `narrative-timeline` | Sama wzmianka genealogiczna nie tworzy nowego zdarzenia z życia Abrahama. |
| `journeys` | Brak wpływu w rozpatrywanym wycinku delty. |
| `theme-occurrences` | Aktualizuje adnotacje dotyczące nowego źródła, jeśli zostały zaakceptowane. |
| `semantic`, `full-text` | Indeksują nowe fragmenty oraz zmienione reprezentacje. |
| `person-context` | Unieważnia instancje obejmujące nową księgę; instancja ograniczona do Rdz może zostać ponownie wykorzystana, jeśli jej kontrakt na to pozwala. |

Cała księga może oczywiście zmienić również inne projekcje, np. czas i przestrzeń innych postaci. Planner nie powinien traktować tej tabeli jako planu całego importu. Dokładny zakres wynika z pełnej delty. Kolejne księgi są importowane analogicznie, aż wszystkie pozycje z manifestu zostaną zaakceptowane i opublikowane w B-full.

#### 16.2.9. Pytania użytkownika po analizie całego korpusu

| Pytanie | Dobór i kompozycja projekcji |
|---|---|
| Gdzie w całej Biblii występuje Abraham? | Entity → Person occurrences → Evidence |
| Jak wygląda genealogia od Abrahama do Jakuba? | Genealogy → ograniczenie podgrafu → Evidence |
| Jakie miejsca występują w opowieściach o Abrahamie? | Event → Journeys → Evidence; opcjonalnie geografia |
| Jakie wydarzenia poprzedzały narodziny Izaaka? | Timeline → porządek częściowy → Evidence |
| Jak motyw przymierza występuje w różnych księgach? | Theme occurrences → grupowanie ksiąg → Evidence |
| Jak różnią się genealogie Mateusza i Łukasza? | Genealogy per source → porównanie sekwencji → Evidence |
| Jak zmienił się wynik po dodaniu komentarza? | Snapshot comparison → Interpretation → Evidence |

Agent AI może wybrać istniejącą projekcję albo zaprogramować nową. Przy pytaniu o genealogię od Abrahama do Jakuba odpowiedź może wskazać kolejność Abraham – Izaak – Jakub, z odwołaniem do Mt 1,2 oraz odpowiednich fragmentów Księgi Rodzaju. Nie wymaga to przekazywania całej Biblii do modelu.

Bardziej złożone pytanie: „Jak motyw przymierza zmienia się między księgami?”. Taka odpowiedź musi podać kryteria przypisania tematu, przykłady źródłowe i odróżnić porównanie częstotliwości od interpretacji teologicznej. Jeżeli klasyfikator nie pokrywa części korpusu, należy jawnie wskazać brak pokrycia. Nie wolno uznawać braku wykrytych wystąpień za dowód braku motywu.

#### 16.2.10. Drugie tłumaczenie, komentarze i alternatywne interpretacje

Po B-full użytkownik może dodać inne wydanie Biblii lub komentarz historyczny czy teologiczny. Nowe tłumaczenie stanowi odrębne źródło, a odpowiadające sobie fragmenty mogą zostać powiązane przez projekcję `edition-alignment`. Wspólna tożsamość postaci nie oznacza identycznej treści twierdzeń w dwóch wydaniach. Zależne przekłady lub komentarze nie muszą stanowić niezależnego potwierdzenia twierdzenia historycznego.

```text
main                         zaakceptowana reprezentacja źródeł
  ├─ ingest/edition-b        propozycje po imporcie drugiego wydania
  ├─ analysis/cross-refs-v2   alternatywny analizator odniesień
  └─ hypothesis/timeline-a   chronologia z jawnymi założeniami
```

Komentarz może wprowadzić osobny artefakt `Interpretation`, z autorem, odnośnikami do tekstu, datą publikacji oraz metodą. Nie powinien nadpisywać treści pierwotnego źródła. Równoległe interpretacje można przechowywać w jednym snapshocie jako odrębne twierdzenia; osobna gałąź jest potrzebna dopiero wtedy, gdy chcemy pracować nad alternatywnym stanem wiedzy lub konfiguracji.

Projekcja porównująca genealogie Mateusza i Łukasza powinna zachować oddzielne sekwencje źródłowe. Rozbieżność jest wynikiem porównania, nie automatycznym dowodem błędu, a propozycja harmonizacji jest osobną interpretacją. System może pokazać różne modele, nie zmuszając użytkownika do zaakceptowania jednego stanowiska.

#### 16.2.11. Kryteria demonstracji oraz test wydajności

1. Zaimportować i oznaczyć pokrycie całego wybranego wydania zgodnie z manifestem.
2. Wykazać stabilność identyfikatorów i poprawne rozróżnianie aliasów oraz homonimów.
3. Zbudować co najmniej trzy projekcje na wspólnym kontrakcie i jedną projekcję złożoną.
4. Porównać build po kolejnych księgach z pełnym deterministycznym rebuild **tego samego zaakceptowanego snapshotu**. Niezależne ponowne ekstrakcje LLM nie są równoważnym testem deterministyczności.
5. Wykazać aktualizację po dodaniu nowej wzmianki i poprawieniu błędnego przypisania encji, bez utraty dowodów.
6. Zmierzyć tokeny, liczbę wywołań, czas analizy, czas materializacji i publikacji, udział trafień cache, rozmiar delty oraz liczbę dotkniętych projekcji.
7. Sprawdzić jakość na ręcznie oznaczonym zbiorze i potwierdzić, że odpowiedzi wskazują konkretne źródła.
8. Zademonstrować, że projekcja `person-context` działa dla innej osoby bez zmiany kodu oraz że nowa projekcja tematyczna nie wymaga modyfikacji Core.

Dodatkowe scenariusze i orientacyjny model kosztów znajdują się w sekcji 13.6. Nie przeprowadzono tych testów; są kryteriami planowanego prototypu.

#### 16.2.12. Co ten przypadek udowodniłby o Genesis?

W pierwszym przykładzie framework reprezentuje wymagania, decyzje i zależności techniczne. W drugim – osoby, opowieści, genealogie, miejsca i interpretacje. Jeżeli oba przypadki można uruchomić na identycznym Core, wspólnym mechanizmie delt, tym samym SDK i tym samym runtime, różniąc się głównie ontologiami, analizatorami i definicjami projekcji, będzie to mocny test uniwersalności architektury.

| Wspólna infrastruktura | Domena techniczna | Domena biblijna |
|---|---|---|
| Artefakt | Wymaganie | Osoba lub temat |
| Wystąpienie | Strona specyfikacji | Werset konkretnego wydania |
| Twierdzenie | Obowiązkowość wymagania | Relacja genealogiczna według źródła |
| Temporalność | Czas obowiązywania | Względny czas narracyjny |
| Graf | Zależności komponentów | Genealogia |
| Projekcja złożona | Analiza wpływu | Kontekst postaci |
| Update | Nowa wersja polityki | Nowa księga lub wydanie |
| Migration | Nowy schemat wpływu | Nowy schemat genealogii |
| Evidence | Strona i blok dokumentu | Wydanie, księga, rozdział, werset |

**Najważniejsze:** Genesis nie powinien zawierać zaszytej na stałe logiki ani wymagań, ani analizy Biblii. Powinien zapewniać mechanizmy, za pomocą których obie te dziedziny można zaprogramować.

### 16.3. Rozszerzenie obu scenariuszy: nawigacja i ewolucja

Poniższe dwa przykłady uzupełniają pełne scenariusze 16.1 i 16.2. Symulują działanie proponowanego frameworka, a nie rzeczywiście wykonane importy lub benchmarki. Wyniki modeli oraz liczby tokenów są ilustracyjne.

#### 16.3.1. Przykład A — dokumentacja techniczna

1. `genesis add specification.pdf` rejestruje dokument, rozbija go na strony i bloki oraz tworzy strukturalny indeks. Model A wyodrębnia wymaganie `REQ-00042`, jego wystąpienia, stan i powiązania.
2. Po walidacji runtime zapisuje snapshot, buduje EDP i oblicza koszty tokenowe. Artefakt ma np. krótki opis (120 tokenów), historię (900), relacje (380) i treść z dowodami (1800); koszt zestawu wynosi 3200 tokenów przy zadanej polityce agregacji. Model A otrzymuje fikcyjny watermark 82 dla opisów nawigacyjnych.
3. Agent dostaje pytanie o obowiązek MFA na kontach serwisowych. Otwiera indeks workspace, sekcję Security, artefakt i wskazane dowody. Podczas pracy odkrywa, że opis indeksu pomija wyjątek opisany na innej stronie.
4. Agent będący modelem B o ocenie 78 zgłasza `EvidenceDiscovered` i `SummaryEnhancement`. Guard nie pozwala mu nadpisać opisu; zachowuje propozycję do niezależnego review. Model A o ocenie 82 także nie może sam zaakceptować swojej nowej wersji.
5. Model C o ocenie 91 i udowodnionej przewadze w tym zadaniu samodzielnie sprawdza dowód. Proponuje rozszerzenie opisu o wyjątek i jego zakres obowiązywania. Kod sprawdza watermark, wersję, uprawnienia, historię i limity. Model decyzyjny może ocenić nowość i zachowanie innych informacji. Po akceptacji powstaje nowy commit oraz watermark 91 dla tego opisu.
6. EDP aktualizuje tylko opis, indeksy nadrzędne, liczniki tokenów oraz zależne projekcje. Jeżeli odkrycie zmieniło również zaakceptowane twierdzenia, ich delta aktualizuje właściwe projekcje temporalne i grafowe. Przy samej zmianie opisu nie przebudowuje się niepowiązanego grafu.
7. Model D o ocenie 95 próbuje później przestawić szyk zdania. Model Quality Gate przepuszcza go do następnych bramek, ale historia i semantyczny guard odrzucają zmianę jako bezwartościową. Ponowna próba powrotu do wersji A bez nowego dowodu również nie przechodzi.

| Rewizja | Model proponujący | Działanie | Wynik |
|---|---:|---|---|
| 1 | A: 82 | Pierwotna ekstrakcja i opis | Accepted |
| 2? | B: 78 | Odkryty wyjątek | Deferred — model poniżej watermarku |
| 2? | A: 82 | Ten sam wyjątek | Deferred — równa jakość |
| 2 | C: 91 | Zweryfikowany wyjątek | Accepted |
| 3? | D: 95 | Parafraza opisu | Rejected — no information gain |
| 3? | D: 95 | Powrót do rewizji 1 | Rejected — historical match |

Przykład nie dotyczy rzeczywistej specyfikacji bezpieczeństwa. Wyjątek musi być potwierdzony źródłem, nie domyślnie dopisany przez AI.

#### 16.3.2. Przykład B — analiza całej Biblii

1. Workspace zawiera jedno określone wydanie Biblii, z zachowaniem podziału księga → rozdział → werset. `genesis analyze` tworzy artefakty osób, miejsc, wydarzeń i motywów, a EDP pozwala przechodzić z indeksu księgi do artefaktu i konkretnych wersetów. Korpus może być rozszerzony o inne wydania lub komentarze, które pozostają odrębnymi źródłami.
2. Model A (fikcyjna ocena 80) tworzy opis `PER-ABRAHAM`: „Abraham, wcześniej Abram, patriarcha; podróże, rodzina i przymierze”. Artefakt zawiera również mapę wystąpień i adresy źródeł. Po zatwierdzeniu opis otrzymuje watermark 80.
3. Agent bada pytanie: „Jak przedstawienie Abrahama zmienia się między Księgą Rodzaju a Nowym Testamentem?”. Odczytuje L0/L1 artefaktu, indeks wystąpień, odpowiednie sekcje Rdz, Rz, Ga, Hbr, Jk oraz ich kontekst źródłowy, nie cały tekst Biblii. Jeśli zadanie dotyczy kompletności, sprawdza także alternatywne aliasy i zakres pokrycia indeksu.
4. Podczas nawigacji odkrywa, że obecny opis nie wskazuje późniejszych interpretacji postaci. Zgłasza `NavigationEnhancement` z referencjami Rz 4, Ga 3, Hbr 11 i Jk 2. Jego własna odpowiedź może wykorzystać przeczytane dowody, niezależnie od tego, czy jego propozycja zostanie zaakceptowana do repozytorium.
5. Model B o wyniku 80 nie ma prawa automatycznie zmienić chronionego opisu. Model C o udokumentowanej przewadze (92) sprawdza odwołania w konkretnym wydaniu i proponuje zwięzły opis: „Abraham (Abram): migracja, przymierze, obietnica potomstwa i genealogia; późniejsze interpretacje wiary, uczynków i obietnicy w Rz 4, Ga 3, Hbr 11 i Jk 2”. Guard sprawdza zachowanie wcześniejszych informacji oraz powiązania z tekstem; w razie utraty istotnej informacji odracza zmianę do poprawienia.
6. Zaakceptowana rewizja aktualizuje lokalne indeksy postaci, motywów i odpowiednich ksiąg. Nowy opis nie jest dowodem historyczności ani rozstrzygnięciem teologicznym. Powiązanie tematyczne nie oznacza bezpośredniego cytowania, a interpretacja AI nie jest tekstem źródłowym.
7. Jeżeli następny model proponuje zamianę „przymierze” na „układ” albo zmianę kolejności wyliczenia bez mierzalnej korzyści, guard sprawdza historię oraz znaczenie terminu i odrzuca poprawkę bez przyrostu wartości. Nowa, faktycznie ważna rozbieżność pomiędzy wydaniami może uzasadnić kolejny kontrolowany przebieg.

| Poziom | Przykładowy odczyt | Cel |
|---|---|---|
| L0 | Abraham, Abram, przymierze, wiara | Rozpoznanie tematu |
| L1 | Krótki opis z najważniejszymi odnośnikami | Wybór zakresów |
| L2 | Zdarzenia, role, motywy, różnice interpretacyjne | Porównanie źródeł |
| L3 | Wystąpienia, dowody, historia rewizji | Audyt wniosków |
| L4 | Wersety i kontekst narracyjny | Weryfikacja odpowiedzi |

#### 16.3.3. Wspólne kryteria akceptacyjne

- Oba scenariusze działają na tym samym Core, Projection SDK, Decision Model SDK i polityce guarda, bez wymogu Neo4j lub pgvector.
- Agent z dostępem read-only do opublikowanych plików potrafi znaleźć dowody, korzystając z indeksów Markdown.
- Liczniki tokenów są sprawdzalne dla konkretnego tokenizera i przeliczane po zmianie zasobu.
- Słabszy lub równy model nie modyfikuje chronionego zasobu; może pozostawić audytowalne odkrycie.
- Lepszy model nie otrzymuje automatycznej akceptacji: zmiana bez nowej wartości, utrata informacji i powrót do starej wersji są kontrolowane.
- EDP można odbudować z zaakceptowanych wejść, bez ponownego generowania ich przez LLM.
- Model decyzyjny jest wymienialny; jego błąd lub abstencja nie powodują niekontrolowanego zapisu.
- Po osiągnięciu limitu bezproduktywnych prób oba scenariusze kończą przebieg refinementu.

Jeżeli ten sam runtime spełni te kryteria w domenie inżynierskiej i literackiej, będzie to mocny test niezależności domenowej architektury. Nadal nie dowiedzie to automatycznie kompletności ekstrakcji ani przewagi wydajnościowej nad innymi rozwiązaniami.

## 17. Implementacja i MVP

### 17.1. Proponowany stos technologiczny

| Warstwa | Technologia / kierunek |
|---|---|
| Core, CLI, runtime | Go |
| API | Echo lub standardowy HTTP |
| Dostęp do relacyjnego magazynu | GORM lub jawne SQL dla operacji masowych |
| Repozytorium | Git + Markdown + JSON/YAML |
| Stan operacyjny i pierwsze projekcje | Pliki / lokalny SQLite (opcjonalny); PostgreSQL jako adapter rozszerzony |
| Semantyka | pgvector |
| Pełny tekst | Lokalny indeks / SQLite FTS; opcjonalnie PostgreSQL FTS |
| Przestrzeń | PostGIS |
| Graf | Lokalny JSON/Markdown w MVP; PostgreSQL i Neo4j jako opcjonalne adaptery |
| Oryginały i duże obiekty | Lokalny CAS / magazyn obiektowy |
| Analiza dokumentów i LLM | Wymienne adaptery, ewentualnie osobny worker konwersji |
| Interfejs agentów | Lokalny Markdown, CLI, opcjonalnie API i MCP |
| Modele decyzyjne | Wymienny adapter, np. basal; kalibracja domenowa |
| Governance | Deterministyczny Policy Engine, historia rewizji i niezależna ocena semantyczna |
| Tokenizacja | Wersjonowane adaptery tokenizerów i cache pomiarów |

Wybór Go, PostgreSQL oraz architektury heksagonalnej jest propozycją implementacyjną, nie warunkiem zgodności z koncepcją Genesis. Kluczowe jest oddzielenie portów domenowych od adapterów infrastrukturalnych.

### 17.2. Moduły Go

```text
cmd/genesis/
internal/
  domain/
    knowledge/
    source/
    delta/
    projection/
    refinement/
    governance/
    modelregistry/
  application/
    ingestion/
    analysis/
    resolution/
    planning/
    runtime/
    query/
    navigation/
    context/
    refinement/
    guard/
  ports/
    repository/
    analyzer/
    materializer/
    objectstore/
    decisionmodel/
    tokenizer/
    benchmarkregistry/
  adapters/
    git/
    postgres/
    neo4j/
    llm/
    basal/
    filesystem/
    sqlite/
    tokenizers/
    documents/
    cli/
    http/
pkg/
  projection-sdk/
  decision-model-sdk/
```

Publiczne SDK nie powinno importować prywatnych szczegółów implementacyjnych Core. W pierwszej wersji projekcje mogą być rejestrowane jako moduły Go kompilowane razem z runtime. Dynamiczne pluginy, RPC, WASM oraz deklaratywny język projekcji mogą pojawić się później. Nie trzeba od razu tworzyć nowego języka programowania.

### 17.3. Zakres MVP

> [Stan realizacji MVP-01–16](roadmap.md#realizacja-mvp) zawiera dowody i warunki zamknięcia poszczególnych pozycji. [Katalog funkcji](features.md#katalog-akcji) podaje aktualną składnię CLI i identyfikatory akcji Go.

| ID | Etap | Kryterium ukończenia |
|---|---|---|
| MVP-01 | Workspace i CLI | `init`, `add`, `status`; poprawne identyfikatory i hashe. |
| MVP-02 | Ingestion | Tekstowy PDF i Markdown przekształcane do stron i bloków z referencjami. |
| MVP-03 | Core | Artefakty, wzmianki, twierdzenia, dowody i relacje zapisywane w Git. |
| MVP-04 | Ekstrakcja | Jeden adapter LLM i prosta identyfikacja istniejących artefaktów. |
| MVP-05 | Delta | Powtórny import jest idempotentny; korekty i usunięcia są reprezentowalne. |
| MVP-06 | Projection SDK | Dwie własne projekcje na wspólnym kontrakcie i jedna projekcja złożona. |
| MVP-07 | Runtime | DAG, checkpointy, invalidacja, aktualizacja przyrostowa i rebuild. |
| MVP-08 | Projekcje | EDP Markdown jako obowiązkowa projekcja lokalna; katalog encji, chronologia i jedna projekcja złożona. |
| MVP-09 | Publikacja | Odczyt spójnej generacji i wznowienie nieudanego builda. |
| MVP-10 | Benchmark | Pomiar importu i aktualizacji oraz porównanie delta/rebuild. |
| MVP-11 | Token Awareness | Liczniki zasobów, agregacja bez duplikatów, przeliczanie przy zmianie treści i tokenizera. |
| MVP-12 | Model Registry | Przypięte wersje i snapshoty benchmarków; blokada modelu niższego, równego i nieznanego. |
| MVP-13 | Evolution Guard | CAS, hashe, trwała historia odrzuceń, wykrycie cykli A→B→A i A→B→C→A. |
| MVP-14 | Decision Model SDK | Co najmniej jeden adapter modelu decyzyjnego (np. basal) lub stub kontraktowy w testach; brak akceptacji przy błędzie/abstencji. |
| MVP-15 | Refinement | Agent proponuje odkrycie; kontrolowana akceptacja aktualizuje EDP przyrostowo; limity kończą jałowe przebiegi. |
| MVP-16 | Testy dwóch domen | Scenariusze 16.3, skuteczność nawigacji i regresji, pomiar kosztów i błędów guarda. |

**Minimalna demonstracja wartości:** zaimportować jeden dokument, stworzyć trzy projekcje, dodać drugi dokument wpływający na istniejące artefakty, pokazać plan aktualizacji, odtworzyć pełny stan projekcji z Git oraz wykazać zgodność wyniku przyrostowego z pełnym buildem.

**Kolejność z v0.3:** MVP-01–05 → MVP-06–09 wraz z MVP-11 (EDP i tokeny) → MVP-12–14 (bezpieczna bramka zapisu) → MVP-15 (uruchomienie refinementu) → MVP-10 i MVP-16 (pomiar i weryfikacja). Testy powinny powstawać od początku, a nie dopiero na końcu. Refinement pozostaje wyłączony, dopóki bramka nie działa. Zewnętrzne bazy, zaawansowane modele, dynamiczny DSL i autonomiczne doskonalenie na dużą skalę nie są warunkami pierwszej demonstracji.

Nie zaczynałbym od budowy rozbudowanego GraphRAG, autonomicznych agentów ani obsługi wszystkich formatów plików. Najpierw należy udowodnić, że kontrakt projekcji jest rozszerzalny i że runtime poprawnie reaguje na zmiany wiedzy.

**Drugi scenariusz akceptacyjny MVP:** odtworzyć analogiczny cykl na wybranych księgach Biblii, a docelowo na pełnym wydaniu (sekcja 16.2). Dodać ontologię i projekcje domenowe bez zmieniania kontraktu Core, SDK i Runtime. Kryterium nie jest kompletność interpretacji religijnych, lecz możliwość programowania dwóch odmiennych domen na jednej infrastrukturze.

### 17.4. Kierunki po MVP

Integracje grafowe, przetwarzanie skanów i obrazów, semantyczny merge, katalog projekcji, polityki wieloużytkownikowe, rozproszeni workerzy, dynamiczne projekcje agentów, integracje z ontologiami OWL/RDF, przestrzeń PostGIS, dane strumieniowe i federacja repozytoriów. Kolejność powinna wynikać z rzeczywistych zastosowań i wyników benchmarków.

## 18. Inspiracje i pozycjonowanie

Genesis łączy idee znane z kilku kategorii systemów. Poniższe odnośniki są materiałem do dalszej analizy, a nie pełnym badaniem konkurencji ani potwierdzeniem nowości projektu. W tej wersji dokumentu sprawdzono publiczny opis basal i metodologię Artificial Analysis; pozostałych wcześniejszych projektów nie weryfikowano ponownie.

| Projekt / wzorzec | Co warto przeanalizować |
|---|---|
| [Git](https://git-scm.com/) | Snapshoty, rozproszona historia, gałęzie i różnice. |
| [Bazel](https://bazel.build/) | Graf zależności, kompilacja przyrostowa i cache. |
| [Differential Dataflow](https://github.com/TimelyDataflow/differential-dataflow) | Przyrostowe obliczenia oraz zmiany dodatnie i ujemne. |
| [Materialize](https://materialize.com/) | Utrzymywanie materializowanych widoków. |
| [Graphiti](https://github.com/getzep/graphiti) | Temporalna reprezentacja wiedzy i rozwiązywanie zmian. |
| [TerminusDB](https://github.com/terminusdb/terminusdb) | Wersjonowanie grafów i semantyczna historia danych. |
| [Microsoft GraphRAG](https://github.com/microsoft/graphrag) | Ekstrakcja encji i relacji oraz wykorzystanie grafu w wyszukiwaniu. |
| [W3C PROV](https://www.w3.org/TR/prov-dm/) | Formalny model pochodzenia danych. |
| [W3C OWL 2](https://www.w3.org/TR/owl2-overview/) | Formalna reprezentacja ontologii i wnioskowanie. |
| CQRS / Event Sourcing | Rozdzielenie modeli zapisu i odczytu, jawne zmiany i replay. |
| [basal](https://github.com/rkinas/basal) | Istniejące modele decyzyjne i ich adaptery; inspiracja dla Decision Engine, nie komponent własny Genesis. |
| [Artificial Analysis](https://artificialanalysis.ai/) / [HELM](https://crfm.stanford.edu/helm/index.html) | Publiczne pomiary modeli i metodologia; źródła danych do rejestru jakości. |

Istotną różnicą projektową jest to, że Genesis nie definiuje jednej docelowej reprezentacji wiedzy. Definiuje rdzeń oraz kontrakty umożliwiające tworzenie, wykonywanie i łączenie wielu reprezentacji. Wcześniej omówione w rozmowie projekty plikowych kompilatorów wiedzy i formaty wymiany powinny zostać poddane osobnemu, zweryfikowanemu przeglądowi przed wyborem własnego formatu.

## 19. Decyzje i pytania otwarte

### 19.1. Rejestr decyzji projektowych

Poniższe decyzje są propozycjami do zatwierdzenia przez autora koncepcji.

| ID | Propozycja | Status |
|---|---|---|
| D-01 | Genesis jest nazwą frameworka; VKPA pozostaje roboczą nazwą wzorca. | Do potwierdzenia |
| D-02 | Git i pliki kanoniczne są podstawą historii wiedzy; bazy są projekcjami. | Zgodne z założeniem |
| D-03 | Czas dziedzinowy jest jawny i niezależny od commitów. | Do potwierdzenia |
| D-04 | Artefakty, wystąpienia, twierdzenia oraz dowody są rozdzielone. | Do potwierdzenia |
| D-05 | Projekcja posiada kontrakt, zależności, wersję i pochodzenie. | Do potwierdzenia |
| D-06 | Projekcje nie zapisują bezpośrednio kanonicznej wiedzy. | Do potwierdzenia |
| D-07 | Runtime wspiera DAG, invalidację i opcjonalne ApplyDelta. | Do potwierdzenia |
| D-08 | Nowe dokumenty aktualizują projekcje; migracje dotyczą kontraktów i schematów. | Do potwierdzenia |
| D-09 | Wymagane projekcje publikują spójny zestaw generacji. | Do potwierdzenia |
| D-10 | Pierwsze MVP działa lokalnie na plikach i Git; Go proponowany jako język, PostgreSQL opcjonalny. | Zaktualizowana propozycja v0.3 |
| D-11 | Wyniki zaakceptowanej pracy niedeterministycznej są trwale przechowywane. | Do potwierdzenia |
| D-12 | Własny język DSL i dynamiczne pluginy nie są wymagane w MVP. | Do potwierdzenia |
| D-13 | EDP Markdown jest obowiązkową projekcją lokalną, niezależną od serwera. | Zgodne z założeniem |
| D-14 | Każdy zasób ma metadane tokenowe z określonym tokenizerem i polityką agregacji. | Zgodne z założeniem; kontrakt do potwierdzenia |
| D-15 | Zaakceptowane opisy AI stanowią trwałe wejścia do odtwarzalnej EDP. | Propozycja |
| D-16 | Model słabszy, równy lub nieznany nie może automatycznie modyfikować chronionej treści. | Zgodne z założeniem |
| D-17 | Watermark jest granularny; porównywalny benchmark i niezależna ocena są warunkami zapisu. | Propozycja |
| D-18 | Pełna historia hashy, wybrane rewizje semantyczne oraz odrzucenia chronią przed oscylacją. | Zgodne z założeniem; implementacja do potwierdzenia |
| D-19 | Zmiana wymaga mierzalnej wartości; jałowe przebiegi kończą się stabilizacją. | Propozycja |
| D-20 | Systemowe modele decyzyjne są wymienialne; basal jest kandydatem adaptera guarda. | Zgodne z założeniem |
| D-21 | Runtime egzekwuje deterministyczne reguły; model nie zatwierdza sam siebie. | Propozycja |
| D-22 | Discovery jest oddzielone od zapisu; refinement ma niezależny budżet. | Propozycja |

### 19.2. Pytania do autora

- [ ] **Q-01. Model wiedzy:** czy kanoniczny artefakt powinien zawierać pełny aktualny stan, czy tylko tożsamość i opis, a stan ma wynikać z twierdzeń?
- [ ] **Q-02. Format:** czy Markdown z front matter jest podstawowym formatem wszystkich artefaktów, czy dane maszynowe powinny być w JSON, a Markdown pełnić funkcję czytelnej reprezentacji?
- [ ] **Q-03. Git:** jaka dokładnie ma być rola gałęzi w hierarchii czasu? Czy są to hipotezy, wersje źródeł, epoki, czy wszystkie te zastosowania?
- [ ] **Q-04. Akceptacja:** kiedy wynik LLM staje się kanoniczną wiedzą? Czy użytkownik akceptuje każdą deltę, tylko konflikty, czy obowiązują konfigurowalne polityki?
- [ ] **Q-05. Tożsamość:** czy artefakty są globalne w obrębie workspace, domeny, organizacji czy federacji wielu repozytoriów?
- [x] **Q-06. Ontologie.** [Profil dziedzinowy](profiles.md) określa początkowe typy i relacje. Analizator proponuje rozszerzenia z dowodami. Odrębna ocena i walidacja poprzedzają aktywację.
- [ ] **Q-07. SDK:** czy projekcje mają być przede wszystkim programowane w Go, deklaratywnie, przez zewnętrzne procesy, czy w kilku trybach?
- [ ] **Q-08. Granica projekcji:** czy każda projekcja musi być odtwarzalna wyłącznie z repozytorium, czy dopuszczamy jawne zewnętrzne wejścia?
- [ ] **Q-09. AI:** czy wnioski generowane w projekcjach są tylko wynikami analiz, czy mogą stać się nową kategorią artefaktów po zatwierdzeniu?
- [ ] **Q-10. Spójność:** czy użytkownik ma zawsze otrzymywać stan jednego commitu, czy niektóre projekcje mogą być dostępne wcześniej z oznaczeniem świeżości?
- [ ] **Q-11. Ekstrakcja:** czy analizatory mają być definiowane jako osobne pluginy, czy jako szczególny typ projekcji z kontrolowanym zapisem?
- [ ] **Q-12. Wydajność:** jaki jest docelowy rozmiar workspace, liczba dokumentów, artefaktów, użytkowników i wymagana latencja aktualizacji?
- [ ] **Q-13. Zakres:** czy Genesis ma być uniwersalnym frameworkiem, czy pierwsza implementacja powinna mieć konkretną domenę referencyjną, np. analizę wymagań?
- [ ] **Q-14. Nazwa:** czy przyjmujemy Genesis i sowę jako znak projektu? Dostępność nazwy w rejestrach pakietów, domenach i znakach towarowych wymaga oddzielnej weryfikacji.
- [ ] **Q-15. Licencja i model dystrybucji:** czy Core i SDK mają być open source? Jakie zasady mają dotyczyć pluginów?

- [ ] **Q-16. Indeksy:** czy główny format to Markdown z JSON jako manifestem, czy wyłącznie Markdown z front matter?
- [ ] **Q-17. Tokeny:** jakie tokenizery obsługiwać domyślnie i czy liczyć wszystkie zasoby po imporcie, czy dodatkowe pomiary na żądanie?
- [ ] **Q-18. Watermark:** czy jednostką ochrony jest plik, sekcja, opis L1/L2, pojedyncze twierdzenie czy ich kombinacja?
- [ ] **Q-19. Modele:** które publiczne benchmarki i kompetencje są obowiązkowe? Jak postępować z modelem lokalnym bez porównywalnego wyniku?
- [ ] **Q-20. Równa jakość:** czy przyjmujemy bezwyjątkową blokadę automatycznego zapisu również dla tego samego modelu po dodaniu nowych dowodów? Domyślnie tak; osobne review pozostaje możliwe.
- [ ] **Q-21. Historia:** ile rewizji semantycznych przekazywać do kontekstu guarda i jak długo zachowywać odrzucone propozycje? Dokładne historyczne hashe mają szerszy zakres.
- [ ] **Q-22. Stabilność:** jakie są budżety, limity prób i warunki ponownego otwarcia epoki?
- [ ] **Q-23. Information gain:** jak mierzyć poprawę opisów, odnośników, kompresji i kompletności oraz jaki próg uznać za istotny?
- [ ] **Q-24. Decision Engine:** którą wersję basal przetestować, jakie inne adaptery dopuścić i jak kalibrować je na obu domenach?
- [ ] **Q-25. Nazewnictwo:** czy JEV ma być wewnętrzną nazwą Evolution Guard? W dokumencie pozostaje robocza, a basal jest istniejącym zewnętrznym modelem.
- [ ] **Q-26. Uprawnienia:** czy lokalne checkouty agentów mają być read-only, a zapis zawsze realizowany przez oddzielny proces?
- [ ] **Q-27. Refinement:** czy propozycje powstają podczas każdego zadania, tylko na żądanie, czy według budżetu i klasy ryzyka?

### 19.3. Miejsce na uwagi autora

> [Bartek] ...

---

## 20. Manifest

> Knowledge is not a database.  
> Knowledge is not a vector index.  
> Knowledge is not a graph.  
> These are representations of knowledge.
>
> Knowledge is programmable.

Genesis rozdziela wiedzę od jej reprezentacji. Dokumenty pozostają źródłami, artefakty posiadają tożsamość, historia jest wersjonowana, twierdzenia mają pochodzenie, a projekcje pozwalają spojrzeć na zgromadzoną wiedzę z różnych perspektyw.

Wiedza może być rozwijana niezależnie od konkretnego modelu AI. Projekcje mogą być programowane, testowane, komponowane, migrowane, aktualizowane przyrostowo i udostępniane innym aplikacjom. Każdy wniosek powinien mieć możliwą do prześledzenia drogę do swoich wejść i materiału źródłowego, w granicach udokumentowanej transformacji.

> Knowledge must evolve, not oscillate.  
> Knowledge must improve, not merely change.  
> Knowledge must preserve its achieved quality.

Wiedza powinna być dostępna lokalnie i posiadać jawny koszt odczytu. Jej reprezentacje powinny doskonalić się wraz z odkryciami i rozwojem modeli, lecz nie wolno utożsamiać zmiany stylistycznej z poprawą. Modele generatywne i decyzyjne są wymienialne; to framework chroni historię, reguły akceptacji, dowody i osiągnięty poziom jakości. Wiedza jest programowalna, wersjonowana, przyrostowa, świadoma tokenów, samodoskonaląca się pod kontrolą oraz oparta na źródłach.

**Genesis — Programmable, Token-Aware, Self-Refining Knowledge Framework**  
**Autor koncepcji: Bartek Blicharski**

---

*Koniec wersji 0.3.0-draft. Kolejnym krokiem jest przegląd przez autora, decyzje D-01–D-22, pytania Q-01–Q-27, formalizacja Core i SDK oraz walidacja EDP i Evolution Guard na obu domenach.*
