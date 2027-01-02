Bonasus 0.1.6-alpha  |  Linux x64 i eksperymentalny Windows x64
Greywolf Forge

Pierwsze uruchomienie

1. Potrzebujesz własnej instalacji Civilization IV z dodatkiem Beyond
   the Sword 3.19. Odszukaj folder, w którym jest Civ4BeyondSword.exe.
   Położenie folderu zależy od instalacji gry.
2. Skopiuj tam Bonasus (Linux) lub Bonasus.exe (Windows). Oba programy,
   oryginalny i nowy, powinny leżeć obok siebie. Zostaw pliki gry bez zmian.
3. Uruchom Bonasus. Jeśli w Linuksie plik nie daje się uruchomić, we
   właściwościach zezwól na wykonywanie go jako programu albo wpisz
   w tym folderze chmod +x Bonasus.
4. Bonasus zaproponuje pobranie brakujących bibliotek z zasadami gry
   dla BTS, Rhye’s and Fall of Civilization i The Road to War. Sprawdzi
   pobrane pliki i zapisze je w Twoim profilu. Jeśli masz już bibliotekę
   BTS, możesz pominąć pobieranie bibliotek scenariuszy. Z zainstalowanymi
   bibliotekami możesz grać bez połączenia z siecią.

Rozpoczęcie i wznowienie gry

W ustawieniach własnej gry możesz od razu wybrać liczbę przeciwników
sterowanych przez komputer. Nadal możesz zmieniać ustawienia każdego
gracza osobno. Dostępny zakres zależy od wybranego GameCore i liczby
zajętych miejsc.

Aby znaleźć zapis z moda, uruchom Bonasusa bez moda i wybierz w menu
gry jednoosobowej opcję wczytania gry. Przy zapisach z profili
zainstalowanych modów zobaczysz nazwę moda w nawiasach kwadratowych.
Wybierz zapis, aby uruchomić odpowiedni mod. Jeśli zapisu brakuje,
sprawdź wersję zainstalowanego moda i wybrany wariant GameCore.

Aktualizacja Bonasusa

W menu Zaawansowane wybierz sprawdzanie aktualizacji. Opcja „Pobierz
i zakończ” pobierze i sprawdzi nowe wydanie z GitHuba. Po zamknięciu gry
Bonasus zachowa poprzedni plik z rozszerzeniem .bak i zainstaluje nowy.
Uruchom grę ponownie. Z wersji starszej niż 0.1.3-alpha przejdź ręcznie,
kopiując nowy program do folderu gry.

Biblioteki, źródła i instrukcje instalacji ręcznej
https://github.com/Greywolf-Forge/Bonasus-Gamecores

Jeśli instalujesz GameCore ręcznie, wybierz pakiet odpowiedni dla wersji
gry lub moda oraz systemu. W katalogu Assets gry lub danego moda umieść
libCvGameCoreDLL.so na Linuksie albo X5GameCore.dll na Windows.
Zachowaj oryginalny CvGameCoreDLL.dll. Zmiany wprowadzone do tego pliku
przez gracza nie przenoszą się automatycznie do biblioteki x64.

Mody

Najpierw zainstaluj sam mod. Wybierz w menu Zaawansowane → Wczytaj mod.
Zielony znacznik oznacza, że można grać. Strzałka pobiera GameCore.
Czerwony krzyżyk oznacza brak zgodnej biblioteki w sprawdzonym katalogu.
Jeśli katalogu nie udało się pobrać, spróbuj ponownie lub wybierz
zainstalowany lokalnie GameCore. Po aktualizacji możesz wybrać starszą
wersję biblioteki. Zatwierdź wybrany mod przyciskiem OK.

Aby gra zawsze uruchamiała się z modem, wpisz Mod = Mods\Nazwa moda
w sekcji [CONFIG] pliku CivilizationIV.ini w danych gracza Bonasusa.

Dla Advanced Civ i Better BTS AI w menu Wczytaj mod wybierz wersję dla
18 lub 48 cywilizacji. Możesz zachować obie. Przy wczytywaniu zapisu użyj
tej, z którą rozpocząłeś grę. Jeśli kopiujesz bibliotekę ręcznie do Assets,
dobierz ją do oryginalnej DLL. Obie wersje RevolutionDCM zainstaluj
w osobnych folderach. BUFFY służy do gry offline bez certyfikacji
Hall of Fame i Game of the Month.

Autor moda może dołączyć własny GameCore zgodny z wbudowanym adapterem.
W menu Wczytaj mod wybierz wersję lokalną. GameCore wykonuje kod natywny.
Przed zatwierdzeniem sprawdź źródło biblioteki i sumę SHA-256. Po zmianie
pliku ponownie sprawdź zgodność zapisów i potwierdź wybraną wersję.
Aby pominąć połączenia z katalogiem i sprawdzanie aktualizacji, uruchom
Bonasusa z --offline jako pierwszą opcją. Wcześniej zainstaluj wymagane
biblioteki. Instrukcja dla autorów modów jest dostępna pod adresem
https://github.com/Greywolf-Forge/Bonasus-Gamecores/blob/gc-7/SDK/Build.md

Profile w tej alfie

  BUFFY 3.19.005                      BUFFY-3.19.005
  Advanced Civ 1.13                    AdvCiv
  K-Mod 1.46                           K-Mod
  Better BTS AI 1.01                   Better BTS AI
  RevolutionDCM 2.90                   RevolutionDCM
  RevolutionDCM 3.00, próbna r701      RevolutionDCM 3.00
  BUG 4.4 bez BULL                     GameCore BTS 3.19
  BULL 1.2 z BUG 4.4                   BUG Mod 4.4
  RFC Dawn of Civilization 1.18.4      RFC Dawn of Civilization
  Rise of Mankind – A New Dawn         Rise of Mankind - A New Dawn
  Realism Invictus 3.81                Realism Invictus
  Realism Invictus 4.0 lub 4.01        Realism
  Chronicles of Mankind 1.3.4          Chronicles of Mankind 1.3.4
  Caveman2Cosmos SVN r11687            Caveman2Cosmos
  Rhye’s and Fall of Civilization      Rhye's and Fall of Civilization
  The Road to War                      The Road to War
  Final Frontier i FfH Age of Ice      GameCore BTS 3.19

Po prawej podano zwykłe nazwy folderów w Mods dla modów z własną
biblioteką. Przy wyborze GameCore liczy się zawartość oryginalnej DLL.
Wersje r1091 i r1093 A New Dawn mają tę samą DLL i korzystają z jednego
GameCore. Po aktualizacji z r1091 do r1093 nie trzeba pobierać go ponownie.

Do przygotowania Chronicles of Mankind 1.3.4 na obu systemach potrzebujesz
własnej instalacji 1.3.3 z grafiką i dźwiękami. W nowym
katalogu zachowaj Assets/BonasusGameCore.source. Nie kopiuj tam DLL
z 1.3.3. Instrukcję znajdziesz na stronie
https://github.com/Greywolf-Forge/Bonasus-Gamecores/tree/main/Mods/Chronicles-of-Mankind/1.3.4

Dla Caveman2Cosmos zainstaluj grę w katalogu, którego pełna ścieżka nie
zawiera polskich liter ani innych znaków spoza ASCII. Inaczej skrypty moda
nie odczytają swoich ustawień.
Zachowaj kopię zapisu. W C2C kolejne decyzje AI mogą różnić się od
tych w oryginale, nawet gdy gra startuje z tego samego zapisu.

Jeśli mod korzysta z BUG, przy pierwszym wejściu do gry utworzy pliki
ustawień. Uruchom grę ponownie, zanim zmienisz opcje BUG, które chcesz
zachować.

Wymagania i ustawienia

Gra dla jednego gracza. Używaj kopii ważnych zapisów. Windows x64 jest
eksperymentalny. Wersję Windows sprawdzamy pod Wine. Daj nam znać, jak
działa u Ciebie na Windows.

Linux wymaga X11 lub XWayland, sterownika Vulkan lub OpenGL oraz
PulseAudio lub zgodnego serwera PipeWire do dźwięku. Katalog tymczasowy
musi pozwalać na uruchamianie programów. Bonasus używa bubblewrap do
izolacji modów. Gdy system odmówi utworzenia przestrzeni nazw użytkownika,
możesz anulować lub jednorazowo uruchomić zaufany mod bez tej izolacji.
Kod moda ma wtedy dostęp do Twoich plików. Domyślna opcja to Anuluj.
Błąd programu uruchamiającego zatrzymuje start moda.

Domyślnie działa Vulkan. Jeśli wystąpi problem z obrazem, wypróbuj OpenGL
na jedną sesję. Ustawienia obrazu i limit klatek znajdziesz w opcjach
gry na karcie Bonasus.

W tej wersji gra zapamiętuje wybrany poziom wygładzania krawędzi
z karty Grafika (Anti-Aliasing MultiSamples). Ustawienie nie wpływa
jeszcze na obraz mapy 3D w trybie Vulkan ani OpenGL.

Dane gracza

Nazwę BonasusX5 w folderach danych zachowaliśmy dla obecnych graczy.
Przy aktualizacji zamknij grę i wymień sam plik wykonywalny Bonasusa.

Na Linuksie gra używa katalogów XDG. Domyślne położenie zapisów BTS
to ~/.local/share/BonasusX5/Documents/My Games/Beyond the Sword/Saves.
Osobne profile modów znajdziesz w ~/.local/share/BonasusX5/mods,
a dziennik sesji w ~/.local/state/BonasusX5/session-*/game.log.

Na Windows szukaj zapisów w Dokumentach, w folderze
BonasusX5\My Games\Beyond the Sword\Saves. Dzienniki znajdziesz
w %LOCALAPPDATA%\BonasusX5\Logs.

Gdy okno gry przestaje odpowiadać, sprawdź najnowszy plik Bonasus-*.log
w tym folderze. Wpisy BonasusWatch podają czas i etap pracy. Kanał win32
zapisuje ocenę okna przez Windows. Kanał window śledzi postęp obsługi okna.
Jeśli możesz, dołącz cały log od startu po sprawdzeniu jego treści. Opóźnienie
może też oznaczać dłuższe ładowanie. Jeśli gra ruszy, podaj czas oczekiwania,
ostatnią czynność oraz używany renderer (Vulkan lub OpenGL).

Pomoc

Wersję Bonasusa sprawdzisz w menu Zaawansowane → Informacje o wersji
lub poleceniem -v. Do zgłoszenia możesz wkleić wynik --diagnostics.
Polecenie podaje dane systemu, procesora i grafiki. Jeśli najnowszy
dziennik zawiera dane o uruchomieniu, zobaczysz też użyty renderer,
kartę, mod i profil GameCore. Dopisz wersję plików moda, mapę, turę
i kroki potrzebne do powtórzenia błędu. Przed wysłaniem sprawdź treść
raportu i usuń prywatne dane z załączanych fragmentów dziennika.

Polecenia opcjonalne w folderze gry

  Linux                             Windows (PowerShell)
  ./Bonasus --version               .\Bonasus.exe --version
  ./Bonasus --diagnostics           .\Bonasus.exe --diagnostics
  ./Bonasus --check                 .\Bonasus.exe --check
  ./Bonasus --check --mod "Realism" .\Bonasus.exe --check --mod "Realism"
  ./Bonasus --renderer opengl       .\Bonasus.exe --renderer opengl
  ./Bonasus --notices Licencje      .\Bonasus.exe --notices Licencje

Polecenie --check sprawdza lokalną instalację bez otwierania okna
i pobierania bibliotek. Użyj go po instalacji GameCore. Ostatnie
polecenie zapisuje noty o składnikach programu w nowym folderze.
