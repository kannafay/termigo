.PHONY: build run test dev package icons
build run test dev package icons:
	pwsh.exe -NoProfile -File ./build.ps1 $@
