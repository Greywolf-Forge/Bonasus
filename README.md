# Bonasus

**A native 64-bit engine for *Civilization IV: Beyond the Sword* 3.19**

[English](#english) · [Polski](#polski) · [Mods / Mody](#mods--mody) · [GameCores](https://github.com/Greywolf-Forge/Bonasus-Gamecores)

| Bonasus 0.1.5-alpha | Download / Pobierz | Run / Uruchom |
| --- | --- | --- |
| **Linux x64** | [Linux · tar.gz](https://github.com/Greywolf-Forge/Bonasus/releases/download/v0.1.5-alpha/Bonasus-0.1.5-alpha-linux-x64.tar.gz) | `Bonasus` |
| **Windows x64** · experimental / eksperymentalna | [Windows · zip](https://github.com/Greywolf-Forge/Bonasus/releases/download/v0.1.5-alpha/Bonasus-0.1.5-alpha-windows-x64.zip) | `Bonasus.exe` |

[Release notes / Lista zmian](https://github.com/Greywolf-Forge/Bonasus/releases/tag/v0.1.5-alpha) · [SHA256SUMS](https://github.com/Greywolf-Forge/Bonasus/releases/download/v0.1.5-alpha/SHA256SUMS)

## English

Play **Beyond the Sword 3.19** in single-player mode with your own copy of the
game. Bonasus keeps your saves and settings separate. On Linux you can play
without Wine. The downloads above contain the engine and documentation.
**GameCore, game files and mods are separate.**

### Start playing

1. Unpack the download. Copy the executable for your system into the folder
   containing `Civ4BeyondSword.exe`. Leave the original files in place.
2. Bonasus checks for the **GameCore** libraries for BTS, Rhye’s and Fall
   and The Road to War. It offers to download any that are missing.
   You can also [install them manually](https://github.com/Greywolf-Forge/Bonasus-Gamecores).
   Once installed, you can play offline.
3. Start a game or open **Advanced → Load a Mod**. Install the mod itself
   first. A green check means it’s ready. Click the arrow to download a
   compatible GameCore.

Use **Advanced → Check for Updates** to look for a newer Bonasus release
on GitHub. If you choose **Download and exit**, the launcher verifies
the package, saves a versioned `.bak` copy and updates the executable.
Start Bonasus again to play. Your settings, saves and mods stay in place.

### Testing the alpha

Use copies of important saves. We tested the experimental
Windows build under Wine and welcome reports from Windows users. In an
[issue](https://github.com/Greywolf-Forge/Bonasus/issues), include the version
from **Advanced → About This Build**, your OS, graphics card, mod, map, turn
and steps to reproduce the problem. Remove private details from logs.

[Installation, requirements and saves](docs/README-EN.txt) · [Build from source](docs/BUILD.md)

## Polski

Do gry potrzebujesz własnej instalacji **Beyond the Sword 3.19**. W tej alfie
zagrasz w trybie dla jednego gracza. Bonasus przechowuje zapisy i ustawienia
osobno. Na Linuksie możesz grać bez Wine. W paczce znajdziesz silnik i dokumentację.
**GameCore, pliki gry i mody instalujesz osobno.**

### Jak zacząć

1. Rozpakuj archiwum. Skopiuj program dla swojego systemu do folderu,
   w którym jest `Civ4BeyondSword.exe`. Zostaw oryginalne pliki na miejscu.
2. Bonasus sprawdzi biblioteki **GameCore** dla BTS, Rhye’s and Fall
   oraz The Road to War. Zaproponuje pobranie tych, których brakuje.
   Możesz też [zainstalować je ręcznie](https://github.com/Greywolf-Forge/Bonasus-Gamecores).
   Po instalacji możesz grać bez internetu.
3. Rozpocznij grę albo wybierz **Zaawansowane → Wczytaj mod**. Najpierw
   zainstaluj sam mod. Zielony znacznik oznacza, że możesz grać.
   Kliknij strzałkę, żeby pobrać zgodną bibliotekę GameCore.

Wybierz **Zaawansowane → Sprawdź aktualizacje**, aby wyszukać nowsze
wydanie Bonasusa na GitHubie. Po wybraniu **Pobierz i zakończ** program
sprawdzi paczkę, zachowa kopię poprzedniej wersji z rozszerzeniem `.bak`
i zaktualizuje plik wykonywalny. Uruchom grę ponownie. Twoje ustawienia,
zapisy i mody pozostaną na miejscu.

### Testy alfy

Korzystaj z kopii ważnych zapisów. Eksperymentalną wersję
dla Windows sprawdziliśmy pod Wine. Daj nam znać, jak działa na Windowsie.
W [zgłoszeniu](https://github.com/Greywolf-Forge/Bonasus/issues) podaj wersję
z menu **Zaawansowane → Informacje o wersji**, system, kartę graficzną, mod,
mapę, turę i kroki potrzebne do odtworzenia błędu. Usuń prywatne dane z logów.

[Instalacja, wymagania i zapisy](docs/README-PL.txt) · [Kompilacja ze źródeł (EN)](docs/BUILD.md)

## Mods / Mody

| Mod | Version / Wersja | GameCore |
| --- | --- | --- |
| BUG | 4.4 | BTS 3.19 |
| Final Frontier, FfH Age of Ice | BTS 3.19 | BTS 3.19 |
| Rhye’s and Fall of Civilization | BTS 3.19 | RFC |
| The Road to War | BTS 3.19 | RtW |
| BULL + BUG | 1.2 + 4.4 | BULL |
| BUFFY | 3.19.005 | BUFFY · offline |
| Advanced Civ | 1.13 | 18 / 48 |
| K-Mod | 1.46 | K-Mod |
| Better BTS AI | 1.01 | 18 / 48 |
| RevolutionDCM | 2.90 / 3.00 preview | r687 / r701 |
| RFC Dawn of Civilization | 1.18.4 | Dawn of Civilization |
| Rise of Mankind – A New Dawn | r1091, r1093 | A New Dawn |
| Caveman2Cosmos | SVN r11687 | C2C |
| Realism Invictus | 3.81, 4.0, 4.01 | RI 3.81 / RI 4.0 / RI 4.01 |
| [Chronicles of Mankind](https://github.com/Greywolf-Forge/Bonasus-Gamecores/tree/main/Mods/Chronicles-of-Mankind/1.3.4) | 1.3.4 | CoM 1.3.4 |

Choose **18 or 48 civilizations** in **Load a Mod** for Advanced Civ and
Better BTS AI. Both libraries can stay installed. Resume a save with the
variant you started with. BUFFY is for offline play without HoF or GOTM
certification. Install the two RevolutionDCM versions in separate folders.

Keep the original DLLs. Bonasus uses their contents to select a compatible
GameCore. A New Dawn r1091 and r1093 share the same library.
For Chronicles of Mankind 1.3.4, use the linked installer instructions and
your own 1.3.3 media. The installer writes a file identifying the rules.
The 1.3.3 media lack some of the newer building models and icons.
For Caveman2Cosmos, install the game in a folder whose full path uses only
ASCII characters. The mod's scripts cannot read their settings otherwise.
Keep a backup. In C2C, the AI can make different decisions from the
original game even when both load the same save.

W menu **Wczytaj mod** wybierz **18 lub 48 cywilizacji** dla Advanced Civ
i Better BTS AI. Możesz zachować obie biblioteki. Wznów zapis z tym samym
wariantem. BUFFY służy do gry offline bez certyfikacji HoF i GOTM.
Dwie wersje RevolutionDCM zainstaluj w osobnych katalogach.

Zachowaj oryginalne pliki DLL. Bonasus dobiera GameCore na podstawie ich
zawartości. Wersje r1091 i r1093 A New Dawn korzystają z tej samej biblioteki.
W przypadku Chronicles of Mankind 1.3.4 kliknij nazwę moda w tabeli.
Instalator korzysta z Twoich plików 1.3.3 i zapisuje oznaczenie wersji reguł.
W plikach 1.3.3 brakuje części modeli i ikon nowych budynków.
Dla Caveman2Cosmos zainstaluj grę w katalogu, którego pełna ścieżka nie
zawiera polskich liter ani innych znaków spoza ASCII. Inaczej skrypty moda
nie odczytają swoich ustawień.
Zachowaj kopię zapisu. W C2C kolejne decyzje AI mogą różnić się od
tych w oryginale, nawet gdy gra startuje z tego samego zapisu.

### Local GameCores / Własne GameCore

Mod authors can [build a local GameCore](https://github.com/Greywolf-Forge/Bonasus-Gamecores/blob/gc-7/SDK/Build.md#lokalne-gamecore--local-gamecores)
for a compatible K-Mod 1.46 or Better BTS AI 1.01 derivative. You can use
the official player without registering the mod. Select the local build
in **Load a Mod**. The library runs native code. Check who supplied it
and verify the SHA-256 before accepting. With all required files installed,
use `--offline` as the first option to skip online checks.

Autorzy modów zgodnych z K-Mod 1.46 lub Better BTS AI 1.01 mogą
[zbudować własny GameCore](https://github.com/Greywolf-Forge/Bonasus-Gamecores/blob/gc-7/SDK/Build.md#lokalne-gamecore--local-gamecores)
i używać oficjalnego programu bez rejestracji moda. Wersję lokalną wybierz
w menu **Wczytaj mod**. Biblioteka wykonuje kod natywny. Przed zatwierdzeniem
sprawdź jej pochodzenie i sumę SHA-256. Po instalacji wszystkich potrzebnych
plików możesz wyłączyć połączenia z katalogiem i sprawdzanie aktualizacji,
podając `--offline` jako pierwszą opcję.

---

Bonasus is an independent project by **Greywolf Forge**.
The engine uses the [MIT licence](LICENSE). Game data, mods and GameCore
packages retain their own terms. See [third-party notices](THIRD-PARTY.txt).

Bonasus to niezależny projekt **Greywolf Forge**. Silnik udostępniamy
na [licencji MIT](LICENSE). Dane gry, mody i pakiety GameCore mają własne
warunki korzystania. Zobacz [informacje o pozostałych składnikach](THIRD-PARTY.txt).
