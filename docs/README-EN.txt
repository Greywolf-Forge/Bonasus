Bonasus 0.1.6-alpha  |  Linux x64 and experimental Windows x64
Greywolf Forge

First launch

1. You need your own installation of Civilization IV with Beyond the Sword
   3.19. Find the folder containing Civ4BeyondSword.exe. The location
   depends on how you installed the game.
2. Copy Bonasus (Linux) or Bonasus.exe (Windows) into that folder. The
   original game and Bonasus should sit side by side. Keep your existing
   game files in place.
3. Start Bonasus. On Linux, if the file will not start, allow it to run as
   a program in its properties or run chmod +x Bonasus in that folder.
4. Bonasus offers to download missing libraries for BTS, Rhye’s and Fall
   of Civilization and The Road to War. It verifies the downloads and
   stores them in your player profile. If you have the BTS library you
   can skip downloading the scenario libraries. You can play offline
   with installed libraries.

Starting or resuming a game

In Custom Game, use the AI count to set several opponents at once.
You can still change individual player slots. The available choices
depend on the active GameCore and the slots already in use.

To find a modded save, start Bonasus without a mod and open Single
Player → Load Game. Entries from installed mod profiles show the mod
name in brackets. Select the save there to load the matching mod.
If the save is missing, check the installed mod and GameCore variant.

Updating Bonasus

Select Check for Updates in the Advanced menu. Choose Download and exit
to get a verified release from GitHub. On exit, Bonasus saves the old
program as a .bak file and installs the new one. Start the game again.
For versions older than 0.1.3-alpha, copy the new program into the game
folder manually.

Libraries, sources and manual installation
https://github.com/Greywolf-Forge/Bonasus-Gamecores

For manual installation choose the package for your game or mod version
and operating system. Place libCvGameCoreDLL.so (Linux) or X5GameCore.dll
(Windows) in the game's or mod's Assets folder. Keep the original
CvGameCoreDLL.dll. Changes to that DLL do not carry over automatically
to the x64 library.

Mods

Install the mod first. Open Advanced → Load a Mod. A green check means
you can play. Use the arrow to download a GameCore. A red cross means
the catalogue has no compatible library. If the catalogue is unreachable,
try again or use a locally installed GameCore. You can switch back to an
older library after updating. Confirm the selected mod with OK.

To start with a mod every time, set Mod = Mods\Mod Name in the [CONFIG]
section of the CivilizationIV.ini in your Bonasus player data.

For Advanced Civ and Better BTS AI, select the 18 or 48 civilization
version in Load a Mod. The installed versions can coexist. Resume each
save with its original variant. If you copy a library into Assets by
hand, match the variant of the original DLL. Use separate folders for
the two RevolutionDCM releases. BUFFY is for offline play and has no
Hall of Fame or Game of the Month certification.

A mod can also include a local GameCore for a compatible built-in
adapter. Select the local version in Load a Mod. A GameCore runs native
code. Check the author and SHA-256 before accepting it. After an update
you may need to approve the new file and check save compatibility.
To skip online checks, start Bonasus with --offline as the first option.
Install the required libraries beforehand. Mod author instructions
https://github.com/Greywolf-Forge/Bonasus-Gamecores/blob/gc-7/SDK/Build.md

Profiles in this alpha

  BUFFY 3.19.005                     BUFFY-3.19.005
  Advanced Civ 1.13                   AdvCiv
  K-Mod 1.46                          K-Mod
  Better BTS AI 1.01                  Better BTS AI
  RevolutionDCM 2.90                  RevolutionDCM
  RevolutionDCM 3.00 preview r701      RevolutionDCM 3.00
  Standalone BUG 4.4                  BTS 3.19 GameCore
  BULL 1.2 with BUG 4.4               BUG Mod 4.4
  RFC Dawn of Civilization 1.18.4     RFC Dawn of Civilization
  Rise of Mankind – A New Dawn        Rise of Mankind - A New Dawn
  Realism Invictus 3.81               Realism Invictus
  Realism Invictus 4.0 or 4.01        Realism
  Chronicles of Mankind 1.3.4         Chronicles of Mankind 1.3.4
  Caveman2Cosmos SVN r11687           Caveman2Cosmos
  Rhye’s and Fall of Civilization     Rhye's and Fall of Civilization
  The Road to War                     The Road to War
  Final Frontier and FfH Age of Ice   BTS 3.19 GameCore

For mods with their own library, the right column lists the usual folder
name under Mods. Bonasus selects a GameCore by the original DLL's contents.
A New Dawn r1091 and r1093 share the same DLL and GameCore. If you update
from r1091 to r1093, you can keep using your installed GameCore.

To set up Chronicles of Mankind 1.3.4 on either system, use your own
1.3.3 installation for graphics and audio. Keep Assets/BonasusGameCore.source in the new
folder and leave the old DLL in 1.3.3. Follow the setup guide at
https://github.com/Greywolf-Forge/Bonasus-Gamecores/tree/main/Mods/Chronicles-of-Mankind/1.3.4

For Caveman2Cosmos, install the game in a folder whose full path uses only
ASCII characters. The mod's scripts cannot read their settings otherwise.
Keep a backup. In C2C, the AI can make different decisions from the
original game even when both load the same save.

Mods that use BUG create their settings files when you first enter a game.
Restart the game before changing BUG options you want to keep.

Requirements and options

Single player. Use copies of important saves. Windows x64 is experimental.
We test the Windows package under Wine and welcome feedback from people
running it on Windows.

Linux needs X11 or XWayland, a Vulkan or OpenGL driver and PulseAudio
or a compatible PipeWire server for sound. The temporary directory must
allow programs to run. Bonasus uses bubblewrap to isolate mods. If the
system denies user namespaces, you can cancel or allow a trusted mod to
run without this sandbox for one launch. The mod code can then access
your files. Cancel is selected by default. A launcher error stops the mod.

The default renderer uses Vulkan. If you have display issues, try OpenGL
for one session. Look under Options → Bonasus for graphics settings and
the frame rate limit.

The Graphics tab saves your Anti-Aliasing MultiSamples selection.
In this release, that setting has no effect on the 3D map in Vulkan
or OpenGL.

Player data

The data folders keep the name BonasusX5 for existing players. To update,
close the game and replace the Bonasus executable.

Linux follows the XDG settings. The default BTS save directory is
~/.local/share/BonasusX5/Documents/My Games/Beyond the Sword/Saves.
Separate mod profiles live in ~/.local/share/BonasusX5/mods.
The session log is ~/.local/state/BonasusX5/session-*/game.log.

On Windows, look in Documents under BonasusX5\My Games\Beyond the Sword\Saves.
Find logs in %LOCALAPPDATA%\BonasusX5\Logs.

If the game window stops responding, check the latest Bonasus-*.log file
in that folder. BonasusWatch entries show the time and stage of work.
The win32 channel records how Windows sees the window. The window channel
tracks the game's own progress. Review the log before sharing it. Include
the full log from startup if possible.
A delay can also be a long load. If the game resumes, include the wait time,
your last action and the renderer in use (Vulkan or OpenGL).

Getting help

To check your Bonasus version, open Advanced → About This Build or run
the game with -v. You can paste the output of --diagnostics into a bug
report. It lists your operating system, CPU and graphics hardware. If the
latest log contains display information, you will also see the renderer,
GPU, mod and GameCore profile used. Add your mod data version, map, turn
and steps to reproduce the issue. Review the report and remove personal
details from any log excerpts before sharing them.

Optional commands in the game folder

  Linux                             Windows (PowerShell)
  ./Bonasus --version               .\Bonasus.exe --version
  ./Bonasus --diagnostics           .\Bonasus.exe --diagnostics
  ./Bonasus --check                 .\Bonasus.exe --check
  ./Bonasus --check --mod "Realism" .\Bonasus.exe --check --mod "Realism"
  ./Bonasus --renderer opengl       .\Bonasus.exe --renderer opengl
  ./Bonasus --notices Licenses      .\Bonasus.exe --notices Licenses

Run --check after installing the GameCore. It checks local files without
opening the game window or downloading libraries. The last command writes
component and licence notices to a new folder.
