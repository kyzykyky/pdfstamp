# Сборка и проверка PDF Stamp

Прикладной код написан на Go. Используются Gio, Cera, Excelize, mscfb, bbolt, sqweek/dialog, пакеты стандартной библиотеки и golang.org/x/image. Версии зафиксированы в go.mod и go.sum. Для оконных систем macOS и Linux нужны CGO и нативные средства сборки. Доступ к сети требуется для первой загрузки модулей при сборке.

## Сборка

Все команды выполняются в корне проекта. Используйте Go 1.27.1 или новее с поддержкой автоматического выбора версии инструментария. Сначала выполните `go mod download`, затем `go test ./...` и `go vet ./...`.

**Windows x64**

```powershell
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/PDFStamp.exe .
```

Файл icon_windows_amd64.syso содержит только значок и сведения о версии. Для регенерации выполните `go run ./tools/icon` и `windres --target=pe-x86-64 -i packaging/windows.rc -o icon_windows_amd64.syso` с MinGW.

**Linux x64**

В Debian или Ubuntu для сборки понадобятся пакеты build-essential, pkg-config, libgtk-3-dev, libwayland-dev, libx11-dev, libx11-xcb-dev, libxkbcommon-dev, libxkbcommon-x11-dev, libegl1-mesa-dev, libgles2-mesa-dev, libxcursor-dev, libxfixes-dev. Флаг novulkan оставляет отрисовку через EGL.

```sh
go test -tags novulkan ./...
go build -trimpath -tags novulkan -ldflags="-s -w" -o dist/PDFStamp .
```

**macOS**

На Mac с Go и Xcode Command Line Tools выполните `bash packaging/macos.sh arm64` для Apple Silicon и `bash packaging/macos.sh amd64` для Intel. Скрипт собирает приложение, ставит и проверяет локальную подпись ad hoc, затем создаёт ZIP. Для подписи Developer ID и нотариального заверения нужны отдельные учётные данные Apple.

## Выпуск через GitHub Actions

1. Обновите версию в README.md, packaging/windows.rc и packaging/Info.plist, увеличьте CFBundleVersion, пересоберите icon_windows_amd64.syso. По желанию добавьте описание в `packaging/releases/X.Y.Z.md`. Без этого файла GitHub сгенерирует описание по истории изменений.
2. Зафиксируйте изменения и отправьте их в main. Для проверки без публикации запустите **PDF Stamp release** на ветке main вручную в Actions.
3. Поставьте на нужный коммит тег `vX.Y.Z` и отправьте только этот тег в origin. Например, для следующей версии выполните `git tag v0.4.2` и `git push origin v0.4.2`.

Файл `.github/workflows/release.yml` запускает тесты и сборку на Windows x64, Linux x64 и двух архитектурах macOS. На Windows и macOS проверяется совпадение версии в ресурсах с тегом. Задание публикации получает права записи через встроенный GITHUB_TOKEN. Отдельный токен не нужен.

Сценарий `packaging/publish.sh` проверяет архивы и готовит SHA256SUMS.txt. После проверки скачанных файлов черновик становится релизом. Уже опубликованные файлы не перезаписываются. При временном сбое запустите **Re-run failed jobs** в Actions. Для проверки результата через Git выполните `git fetch origin refs/notes/pdfstamp-releases:refs/notes/pdfstamp-releases` и `git notes --ref=pdfstamp-releases show v0.4.1^{commit}` с нужным тегом. В PowerShell заключите выражение с фигурными скобками в одинарные кавычки.

## Тесты

- `go test -count=1 -v -run 'TestLibrary|TestImportDuplicates|TestRollback' .` проверяет импорт библиотеки во временную БД. Покрыты повторный импорт, разные способы сжатия PNG, совпадающие названия, история, дубликаты внутри архива и откат при повреждённой записи.

- `go test -count=1 -v .` выполняет автономные тесты на встроенных данных. Тесты внешних файлов пропускаются, если не указаны переменные окружения.
- `--demo` открывает демонстрационный счёт. `--smoke-test` использует временную библиотеку, открывает настоящее окно, выводит учебный PDF с двумя изображениями и завершает работу после двух кадров. Успех соответствует коду возврата 0.
- `PDFSTAMP_EXAMPLES=1` при запуске тестов создаёт демонстрационный PDF и два прозрачных PNG в output/pdf.
- `PDFSTAMP_SCREENSHOTS=1` включает сохранение снимков отрисовки Gio в tmp/ui. Нужен доступный графический драйвер. Тест TestWorkspace без снимков тоже передаёт нажатия и движения через маршрутизатор событий Gio.
- `PDFSTAMP_TEST_PDF` задаёт путь к дополнительному PDF. В испытаниях использовался [файл W3C](https://www.w3.org/WAI/ER/tests/xhtml/testfiles/resources/pdf/dummy.pdf).
- `go test -run '^TestGo' .` проверяет встроенный движок на синтетических книгах, включая формулы, скрытые данные, область печати, BIFF8, длинные листы, ошибки и повторное чтение PDF. Офисная программа не требуется.
- `PDFSTAMP_TEST_EXCEL` задаёт путь к доверенному XLSX или XLS. Тест интеграции использует обычный приоритет конвертеров. Для явного выбора Calc задайте `PDFSTAMP_SOFFICE`. Проверяются три варианта разбивки, формат A4, сохранение без отметок и с печатью, отдельная страница, отмена и удаление рабочих копий. Тест интерфейса отдельно выбирает встроенный конвертер.
- Без Office тест `TestWindowsDispatch` обращается к реальному Windows COM через Scripting.Dictionary. `TestExcelPrintContract` проверяет вызовы Excel на имитации, `TestExcelChoice` проверяет приоритет и переключение конвертеров. Для сквозной проверки экспорта Microsoft Excel нужен компьютер с зарегистрированным Excel.Application.
- Для испытаний с Calc использовались [русскоязычный счёт Abacurio](https://abacurio.com/ru/besplatnye-instrumenty/shablon-scheta-na-oplatu-excel/) и [книги datasets из readxl](https://readxl.tidyverse.org/reference/readxl_example.html) в XLSX и XLS. Эти файлы в поставку не входят.
- `TestDragFrames` проверяет удержание точки захвата при увеличении, смещении холста и повороте объекта. При `PDFSTAMP_SCREENSHOTS=1` сверяется положение на растровых кадрах при 100%, 125% и 150%. Также проверяется смещение движения при верных координатах отпускания. `TestSearchPosition` измеряет расположение подсказки и введённой строки на тех же масштабах.
- `PDFSTAMP_SCANS` задаёт каталог с файлами signature-real.jpg и stamp-real.jpg. В нём создаются контрольные изображения. Тестовые сканы не входят в дистрибутивы. В проверке использовались [подпись Льва Толстого, источник Adams Hamilton](https://commons.wikimedia.org/wiki/File:Signature_of_Leo_Tolstoy.jpg) по [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/) и [почтовый штемпель, скан Леонида Джепко](https://commons.wikimedia.org/wiki/File:FieldPostPostmark.jpg). Проверялись удаление фона, обрезка, масштабирование и выбор цвета. В демонстрационный счёт эти изображения не вставлялись.
- После создания примера запустите `python tools/verify.py` с установленными pypdf, Pillow и pdftoppm из Poppler. Проверяются текст, поворот, границы страниц и видимый диаметр круглого оттиска на растре 144 dpi. Сравнение текста допускает добавленный PDF-парсером завершающий перевод строки.
- `tools/fixtures.py` воспроизводит исходный комплект примеров из графических примитивов на Windows с Arial, ReportLab, pypdf и Poppler. Python и Poppler нужны исключительно для вспомогательных проверок и генерации данных. Пользовательское приложение их не вызывает.

## Устройство проекта

- main.go, style.go, sidebar.go — окно, управление документом, библиотека и оформление.
- canvas.go, properties.go — координаты просмотра, ввод, вращение, масштаб, слои и перенос между страницами.
- document.go — геометрия в пунктах PDF, история действий и экспорт с записью через временный файл.
- imaging.go, photo.go — нормализация фото, маска прозрачности, отбор цвета, ручная обрезка, ластик и редактор объекта.
- library.go — база bbolt, поиск и перенос библиотеки.
- workbook_xlsx.go использует Excelize для данных, формул и стилей, а XML листа для размеров и границ пустых ячеек. workbook_xls.go читает поток Workbook через mscfb и разбирает записи BIFF8. Макросы и программы формул XLS не исполняются.
- workbook.go и sheetdraw.go раскладывают видимые ячейки по страницам, объединяют соседние границы и рисуют текст и линии через Cera в памяти. При подборе масштаба используются целые проценты от 10%. Для печатной сетки применена поправка 0,999 по измерениям PDF LibreOffice Calc 24.2.5. Она не меняет кегль и толщину линий.
- sheetfont.go выбирает начертания из системных шрифтов по фиксированному списку и проверяет ограничения на встраивание подмножества. В поставку входит Liberation Sans из модуля github.com/go-fonts/liberation. Ширина столбцов рассчитывается по самой широкой цифре основного стиля книги. Тесты TestGoInvoiceTypography и TestGoTableRules проверяют наследование шрифта, ширину, высоту строк и непрерывность линий.
- import.go, office*.go — окно импорта, запуск локального [конвертера LibreOffice](https://help.libreoffice.org/latest/en-US/text/shared/guide/start_parameters.html), отмена, запуск в отдельном профиле.
- excel_windows.go запускает отдельный экземпляр Excel через go-ole, изменяет PageSetup видимых листов для A4 и вызывает [ExportAsFixedFormat](https://learn.microsoft.com/en-us/office/vba/api/excel.workbook.exportasfixedformat). Открытые пользователем книги не подключаются. Все COM-объекты используются в одном потоке.
- Для Calc модуль printlayout.go меняет параметры печати в копии листов XLSX. В режимах A4 старый XLS сначала конвертируется в XLSX. Для исходной разметки XLS передаётся в Calc напрямую.
- sheetpages.go проверяет разбивку по закладкам Calc и собирает фрагменты очень длинного листа на A4, сохраняя векторный текст.
- Файлы с окончанием _test.go проверяют интерфейс, обработку ошибок, импорт и экспорт.
