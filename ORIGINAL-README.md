# Домашнее облако (HomeCloud)

Android + Windows, только домашний Wi-Fi / локальная IPv4-подсеть. Файлы живут
в выбранной пользователем папке. Руководство: GUIDE-RU.txt.

**Windows.** Go 1.25 или новее, стандартная библиотека. Проверенная сборка
использовала Go 1.27.5. В каталоге host выполните `go test ./...`, затем
`go build -buildvcs=false -trimpath -ldflags="-s -w" -o HomeCloud.exe .`
на Windows x64. Для cross-build на Linux: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`
перед командой сборки. Панель в браузере использует только встроенные ресурсы.

**Android.** Google Android SDK Platform 35 + Build Tools 35.0.0, JDK 17+ с
модулями jdk.compiler и jdk.jartool, bash, zip, realpath (Linux). Задайте
ANDROID_HOME, HC_KEYSTORE (ваш собственный PKCS12), HC_PASSFILE (файл пароля),
HC_ALIAS (по умолчанию homecloud-release), OUT (путь к APK) и запустите
`bash scripts/build-android.sh`. Этот архив намеренно не содержит ключей.
Для обновления ранее установленного пакета нужен тот же приватный ключ.
Ключ не хранится в проекте. minSdk 26; targetSdk 35; com.toha.homecloud.

**Проверки.** В host: `go test -count=1 ./...`. В android:
`sh qr-tests/run.sh` (понадобится Node.js и JDK). Полный дымовой тест хоста:
`python3 tests/smoke-host.py /path/to/host-linux` на Linux с частным IPv4
и доступом к локальным сетевым сокетам. Все тесты создают синтетические данные.

**Третьесторонний код.** Встроенный QR-генератор в host/control/qr.js,
уведомление в host/control/NOTICE.txt. QR-сканер Android использует ZXing core
3.5.3 (Apache License 2.0), лицензия в android/app/src/main/assets/licenses/.
Других зависимостей времени исполнения нет; Windows использует стандартные
компоненты системы, включая Windows PowerShell для списка интерфейсов и выбора папки.
