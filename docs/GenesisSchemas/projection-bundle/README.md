# Pakiet projekcji v1

[JSON Schema](schema.json) · [Definicja](../projection-definition/README.md) · [Przenoszenie między projektami](../../projection-designer.md)

`genesis.projection-bundle/v1` jest lokalnym zapisem przypięcia i formatem eksportu. `target` wskazuje `id@wersja`. `definitions` zaczyna się od definicji celu i zawiera dokładne wersje wszystkich rodziców i zależności. Limit wynosi 128 definicji oraz 2 MiB na pakiet. Kolejność ustala `projection.Pack`. `sha256` obejmuje cel i kanoniczne definicje. Kontrola wykrywa przypadkowe uszkodzenia. Autorstwo należy zweryfikować osobno.

Zapisuj zmiany jako nową [definicję](../projection-definition/projection.json) poprzez `project import`. Ręczna zmiana wyeksportowanego pakietu unieważni sumę kontrolną. Po instalacji można wykonać budowę bez dostępu do pierwotnej biblioteki. Pakiet nie zawiera zgody na automatyczne wywołania AI.

Kod [rejestru](../../../analysis/projection_registry.go) waliduje strukturę przed zapisem. [Test CLI](../../../internal/adapters/cli/recipes_test.go) przenosi pakiet do kolejnego workspace i wykonuje budowę po odłączeniu biblioteki.
