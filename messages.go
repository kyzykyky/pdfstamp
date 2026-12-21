package main

// Both catalogs use the same fields. User content never passes through translation.
type catalog struct {
	autosaveOff, clearLayoutsTitle, clearLayoutsBody, clearActive, clearLayouts, clearedLayouts                                                               string
	oldest, updatedFirst, addedPeriod, allTime, lastWeek, lastMonth, olderMonth, olderYear, sortTitle                                                         string
	closeLayout, discardLayout, yes, no                                                                                                                       string
	imagesTab, layoutsTab, layoutSaved, layoutOpened, layoutError, noLayouts, layoutHint, deleteLayout, confirmLayout, layoutDetails, saveSource, layoutLocal string
	objects, objectCount, objectPage, sheetGrain, insertAction, insertOn                                                                                      string
	turnLeft, turnRight                                                                                                                                       string
	askPasteFile, askPasteImage, clipPhotoName                                                                                                                string
	previewUnavailable                                                                                                                                        string
	dirt, blur, fromClipboard, clipEmpty, clipImage, clipFile, clipBusy, clipLoading, clipExcel, clipHint                                                     string
	dropOne, dropBusy, dropInvalid                                                                                                                            string
	errorTitle                                                                                                                                                string
	confirmTitle                                                                                                                                              string
	replaceFile                                                                                                                                               string
	saveFile                                                                                                                                                  string
	homeDir                                                                                                                                                   string
	downloadsDir                                                                                                                                              string
	desktopDir                                                                                                                                                string
	docsDir                                                                                                                                                   string
	fileName                                                                                                                                                  string
	folderName                                                                                                                                                string
	makeFolder                                                                                                                                                string
	folderPath                                                                                                                                                string
	emptyFolder                                                                                                                                               string
	readingDir                                                                                                                                                string
	badName                                                                                                                                                   string
	formats                                                                                                                                                   string
	goPath                                                                                                                                                    string
	exitApp                                                                                                                                                   string
	unsavedChanges, discardExit, keepEditing                                                                                                                  string
	bothEditors                                                                                                                                               string
	undo, redo, cut, copyItem, paste, move, zoom, wheel, arrows, cancelDrag, documentKeys, photoKeys                                                          string
	// Workspace
	libraryUnavailable, confirmClose, demoFailed, confirmOpen, openDocument   string
	documentFilter, signedPDF, saveCopy, confirmReplace, pageSuffix           string
	markedSuffix, saved, openFirst, added, demoFilename, demoSignature        string
	demoStamp, demoHint, openFile, savePDF, localLibrary, shortcuts, savePage string
	totalItems, welcome, welcomeHint, openExample, localProcessing            string

	// Library
	library, addImage, searchHint, recent, byName, byDate, byUsage, noImages string
	addStampHint, addSignatureHint, noMatches, dragHint, exportLibrary       string
	archiveFilename, backupSaved, importLibrary, importTitle, confirmImport  string
	importSummary, imageWidth, chooseImage, imageFilter, lastUsedDate        string

	// Properties
	properties, pageSize, pageDimensions, selectHint, orAddHint, fromLibraryHint string
	resizeHint, rotateHint, preciseHint, shiftHint, width, angle, opacity        string
	centerX, centerY, invalidProperties, moveToPage, bringForward                string
	sendBack, duplicate, removeFromPage                                          string

	// Image editor
	enterWidth, savedToLibrary, back, newImage, editImage, saveToLibrary   string
	thisCopy, resetFilters                                                 string
	saveAndInsert, name, nameHint, pageWidth, processing                   string
	backgroundRemoval, removeSpecks, saturation, allInk, blueInk, blackInk string
	exportPNG, pngSaved, deleteImage, confirmDelete, imageDeleted, crop    string
	eraser, result, original, cropHint, eraseHint, transparencyHint        string

	// Excel import
	importExcel, converted, preparingPDF, cleaningUp, workbookUnchanged, cancel  string
	converter, noOfficeNeeded, fitWidth, fitWidthHint, fitWidthDetail, fitPage   string
	fitPageHint, fitPageDetail, fromWorkbook, fromWorkbookHint                   string
	fromWorkbookDetail, basicPrintSettings, layoutWarning, checkTotals, noCharts string
	onePDF, openAsPDF                                                            string

	// PDF preview
	previewError string

	// PDF files
	readPDF, noPages, invalidPageSize, placeImageFirst, protectOriginal string
	signedDocument, verifyPDF                                           string

	// Images
	imageTooLarge, invalidFile, noInk string

	// Library validation
	invalidName, invalidWidth, invalidImage, damagedArchive, verifyImage string
	invalidArchive                                                       string

	// Converters
	builtIn, officePath, expectedWorkbook, readXLSX, excelTimeout, excelFailure string
	importTimeout, launchCalc, calcNoOutput, prepareXLSX                        string

	// Microsoft Excel
	launchExcel, newExcel, verifyExcel, identifyExcel, missingObject           string
	unknownProperty, openWorkbook, a4Unavailable, noVisibleSheets, sheetBounds string
	createPDF                                                                  string

	// Print settings
	tooManyParts, xlsxTooLarge, sheetTooLarge, noWorksheets, unknownSheet string
	invalidXML, emptySheet                                                string

	// LibreOffice
	calcBounds string

	// Built-in converter
	sheetLimit, invalidSheet, conversionError, noPrintableData, pageMargins string

	// XLS
	xlsFormat, xlsProtected, xlsPrintArea, xlsCellError, formulaResult string

	// XLSX
	missingPrintArea, rectangularArea, officeRequired, cellError, calculateCell string

	// Guided tutorial
	tour, tourTitle, tourIntro, tourPrivacy, tourReplay, tourStart, tourSkip     string
	tourExit, tourStep, tourNext, tourFinish, tourLoadTitle, tourLoadBody        string
	tourAddTitle, tourAddBody, tourCleanTitle, tourCleanBody, tourContrastTitle  string
	tourContrastBody, tourNameTitle, tourNameBody, tourInsertTitle               string
	tourInsertBody, tourMoveTitle, tourMoveBody, tourSizeTitle, tourSizeBody     string
	tourStampTitle, tourStampBody, tourStampEditTitle, tourStampEditBody         string
	tourRotateTitle, tourRotateBody, tourSaveTitle, tourSaveBody, tourSavedTitle string
	tourSavedBody, tourSignature, tourFile, tourOutput, tourTag, tourInvoice     string
	tourDisclaimer, tourService, tourQuantity, tourAmount, tourItem1, tourItem2  string
	tourTotal, tourSignHere, tourStampHere                                       string
}
