package djvu

func decodeJb2Image(data []byte, shared *Jb2Dict, pool *[]byte) (*Bitmap, error) {
	zp, err := NewZpDecoder(data)
	if err != nil {
		return nil, ErrJb2ZpInitFailed
	}

	recordTypeCtx := newNumContext()
	imageSizeCtx := newNumContext()
	symbolWidthCtx := newNumContext()
	symbolHeightCtx := newNumContext()
	inheritDictSizeCtx := newNumContext()
	coordCtx := newCoordContexts()
	symbolIndexCtx := newNumContext()
	symbolWidthDiffCtx := newNumContext()
	symbolHeightDiffCtx := newNumContext()
	horizAbsLocCtx := newNumContext()
	vertAbsLocCtx := newNumContext()
	commentLengthCtx := newNumContext()
	commentOctetCtx := newNumContext()

	var directBitmapCtx [1024]byte
	var refinementBitmapCtx [2048]byte
	var refinementBitmapCtxP [2048]uint16
	for i := range refinementBitmapCtxP {
		refinementBitmapCtxP[i] = 0x8000
	}

	totalSymPixels := 0
	totalBlitPixels := 0

	rtype := decodeNum(zp, recordTypeCtx, 0, 11)
	initialDictLength := 0
	if rtype == 9 {
		initialDictLength = int(decodeNum(zp, inheritDictSizeCtx, 0, 262142))
		rtype = decodeNum(zp, recordTypeCtx, 0, 11)
	}
	_ = rtype

	imageWidth := decodeNum(zp, imageSizeCtx, 0, 262142)
	if imageWidth == 0 {
		imageWidth = 200
	}
	imageHeight := decodeNum(zp, imageSizeCtx, 0, 262142)
	if imageHeight == 0 {
		imageHeight = 200
	}

	var flagCtx byte
	if zp.DecodeBit(&flagCtx) {
		return nil, ErrJb2BadHeaderFlag
	}

	var initialSymbols []jbm
	if initialDictLength > 0 {
		initialSymbols, err = sharedSymbols(shared, initialDictLength)
		if err != nil {
			return nil, err
		}
	}
	dict := newJbmDict(initialSymbols)

	pageSize := int(imageWidth) * int(imageHeight)
	if pageSize > maxPagePixels {
		return nil, ErrJb2ImageTooLarge
	}
	pageBm := NewBitmap(int(imageWidth), int(imageHeight))
	layout := newLayoutState(imageHeight)

	recordCount := 0
	for {
		if zp.SyntheticBytes() > zpEOFSlackBytes {
			return nil, ErrJb2Truncated
		}
		if recordCount >= maxRecords {
			return nil, ErrJb2TooManyRecords
		}
		recordCount++

		rtype = decodeNum(zp, recordTypeCtx, 0, 11)
		switch rtype {
		case 1:
			w := decodeNum(zp, symbolWidthCtx, 0, 262142)
			h := decodeNum(zp, symbolHeightCtx, 0, 262142)
			if err := checkSymbolDecodeBudget(zp, w, h, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			bm, err := decodeBitmapDirect(zp, &directBitmapCtx, w, h, pool)
			if err != nil {
				return nil, err
			}
			x, y := decodeSymbolCoords(zp, coordCtx, &layout, bm.width, bm.height)
			if err := checkBlitBudget(&bm, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, &bm, x, y)
			dict.push(bm.cropAndRecycle(pool))

		case 2:
			w := decodeNum(zp, symbolWidthCtx, 0, 262142)
			h := decodeNum(zp, symbolHeightCtx, 0, 262142)
			if err := checkSymbolDecodeBudget(zp, w, h, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			bm, err := decodeBitmapDirect(zp, &directBitmapCtx, w, h, pool)
			if err != nil {
				return nil, err
			}
			dict.push(bm.cropAndRecycle(pool))

		case 3:
			w := decodeNum(zp, symbolWidthCtx, 0, 262142)
			h := decodeNum(zp, symbolHeightCtx, 0, 262142)
			if err := checkSymbolDecodeBudget(zp, w, h, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			bm, err := decodeBitmapDirect(zp, &directBitmapCtx, w, h, pool)
			if err != nil {
				return nil, err
			}
			x, y := decodeSymbolCoords(zp, coordCtx, &layout, bm.width, bm.height)
			if err := checkBlitBudget(&bm, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, &bm, x, y)
			bm.recycleInto(pool)

		case 4:
			if dict.isEmpty() {
				return nil, ErrJb2EmptyDictReference
			}
			index := int(decodeNum(zp, symbolIndexCtx, 0, int32(dict.len()-1)))
			if index >= dict.len() {
				return nil, ErrJb2InvalidSymbolIndex
			}
			wdiff := decodeNum(zp, symbolWidthDiffCtx, -262143, 262142)
			hdiff := decodeNum(zp, symbolHeightDiffCtx, -262143, 262142)
			ref := dict.at(index)
			cbmW := ref.width + wdiff
			cbmH := ref.height + hdiff
			if err := checkSymbolDecodeBudget(zp, cbmW, cbmH, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			cbm, err := decodeBitmapRef(zp, &refinementBitmapCtx, &refinementBitmapCtxP, cbmW, cbmH, ref, pool)
			if err != nil {
				return nil, err
			}
			x, y := decodeSymbolCoords(zp, coordCtx, &layout, cbm.width, cbm.height)
			if err := checkBlitBudget(&cbm, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, &cbm, x, y)
			dict.push(cbm.cropAndRecycle(pool))

		case 5:
			if dict.isEmpty() {
				return nil, ErrJb2EmptyDictReference
			}
			index := int(decodeNum(zp, symbolIndexCtx, 0, int32(dict.len()-1)))
			if index >= dict.len() {
				return nil, ErrJb2InvalidSymbolIndex
			}
			wdiff := decodeNum(zp, symbolWidthDiffCtx, -262143, 262142)
			hdiff := decodeNum(zp, symbolHeightDiffCtx, -262143, 262142)
			ref := dict.at(index)
			cbmW := ref.width + wdiff
			cbmH := ref.height + hdiff
			if err := checkSymbolDecodeBudget(zp, cbmW, cbmH, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			cbm, err := decodeBitmapRef(zp, &refinementBitmapCtx, &refinementBitmapCtxP, cbmW, cbmH, ref, pool)
			if err != nil {
				return nil, err
			}
			dict.push(cbm.cropAndRecycle(pool))

		case 6:
			if dict.isEmpty() {
				return nil, ErrJb2EmptyDictReference
			}
			index := int(decodeNum(zp, symbolIndexCtx, 0, int32(dict.len()-1)))
			if index >= dict.len() {
				return nil, ErrJb2InvalidSymbolIndex
			}
			wdiff := decodeNum(zp, symbolWidthDiffCtx, -262143, 262142)
			hdiff := decodeNum(zp, symbolHeightDiffCtx, -262143, 262142)
			ref := dict.at(index)
			cbmW := ref.width + wdiff
			cbmH := ref.height + hdiff
			if err := checkSymbolDecodeBudget(zp, cbmW, cbmH, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			cbm, err := decodeBitmapRef(zp, &refinementBitmapCtx, &refinementBitmapCtxP, cbmW, cbmH, ref, pool)
			if err != nil {
				return nil, err
			}
			x, y := decodeSymbolCoords(zp, coordCtx, &layout, cbm.width, cbm.height)
			if err := checkBlitBudget(&cbm, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, &cbm, x, y)
			cbm.recycleInto(pool)

		case 7:
			if dict.isEmpty() {
				return nil, ErrJb2EmptyDictReference
			}
			index := int(decodeNum(zp, symbolIndexCtx, 0, int32(dict.len()-1)))
			if index >= dict.len() {
				return nil, ErrJb2InvalidSymbolIndex
			}
			ref := dict.at(index)
			x, y := decodeSymbolCoords(zp, coordCtx, &layout, ref.width, ref.height)
			if err := checkBlitBudget(ref, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, ref, x, y)

		case 8:
			w := decodeNum(zp, symbolWidthCtx, 0, 262142)
			h := decodeNum(zp, symbolHeightCtx, 0, 262142)
			if err := checkSymbolDecodeBudget(zp, w, h, &totalSymPixels, maxPageSymbolPixels); err != nil {
				return nil, err
			}
			bm, err := decodeBitmapDirect(zp, &directBitmapCtx, w, h, pool)
			if err != nil {
				return nil, err
			}
			left := decodeNum(zp, horizAbsLocCtx, 1, imageWidth)
			top := decodeNum(zp, vertAbsLocCtx, 1, imageHeight)
			x := left - 1
			y := top - h
			if err := checkBlitBudget(&bm, &totalBlitPixels); err != nil {
				return nil, err
			}
			blitToBitmap(pageBm, &bm, x, y)
			bm.recycleInto(pool)

		case 9:
			// already consumed in preamble

		case 10:
			length := int(decodeNum(zp, commentLengthCtx, 0, 262142))
			for i := 0; i < length; i++ {
				decodeNum(zp, commentOctetCtx, 0, 255)
			}

		case 11:
			return pageBm, nil

		default:
			return nil, ErrJb2UnknownRecordType
		}
	}
}

func decodeJb2Dict(data []byte, inherited *Jb2Dict) (*Jb2Dict, error) {
	pool := make([]byte, 0)
	zp, err := NewZpDecoder(data)
	if err != nil {
		return nil, ErrJb2ZpInitFailed
	}

	recordTypeCtx := newNumContext()
	imageSizeCtx := newNumContext()
	symbolWidthCtx := newNumContext()
	symbolHeightCtx := newNumContext()
	inheritDictSizeCtx := newNumContext()
	symbolIndexCtx := newNumContext()
	symbolWidthDiffCtx := newNumContext()
	symbolHeightDiffCtx := newNumContext()
	commentLengthCtx := newNumContext()
	commentOctetCtx := newNumContext()

	var directBitmapCtx [1024]byte
	var refinementBitmapCtx [2048]byte
	var refinementBitmapCtxP [2048]uint16
	for i := range refinementBitmapCtxP {
		refinementBitmapCtxP[i] = 0x8000
	}

	totalSymPixels := 0

	rtype := decodeNum(zp, recordTypeCtx, 0, 11)
	initialDictLength := 0
	if rtype == 9 {
		initialDictLength = int(decodeNum(zp, inheritDictSizeCtx, 0, 262142))
		rtype = decodeNum(zp, recordTypeCtx, 0, 11)
	}
	_ = rtype

	_ = decodeNum(zp, imageSizeCtx, 0, 262142)
	_ = decodeNum(zp, imageSizeCtx, 0, 262142)

	var flagCtx byte
	if zp.DecodeBit(&flagCtx) {
		return nil, ErrJb2BadHeaderFlag
	}

	var initialInh []jbm
	if initialDictLength > 0 {
		if inherited == nil {
			return nil, ErrJb2MissingSharedDict
		}
		if initialDictLength > len(inherited.symbols) {
			return nil, ErrJb2InheritedDictTooLarge
		}
		initialInh = inherited.symbols[:initialDictLength]
	}
	dict := newJbmDict(initialInh)

	recordCount := 0
	for {
		if zp.SyntheticBytes() > zpEOFSlackBytes {
			return nil, ErrJb2Truncated
		}
		if recordCount >= maxRecords {
			return nil, ErrJb2TooManyRecords
		}
		recordCount++

		rtype = decodeNum(zp, recordTypeCtx, 0, 11)
		switch rtype {
		case 2:
			w := decodeNum(zp, symbolWidthCtx, 0, 262142)
			h := decodeNum(zp, symbolHeightCtx, 0, 262142)
			if err := checkSymbolDecodeBudget(zp, w, h, &totalSymPixels, maxTotalSymbolPixels); err != nil {
				return nil, err
			}
			bm, err := decodeBitmapDirect(zp, &directBitmapCtx, w, h, &pool)
			if err != nil {
				return nil, err
			}
			dict.push(bm.cropAndRecycle(&pool))

		case 5:
			if dict.isEmpty() {
				return nil, ErrJb2EmptyDictReference
			}
			index := int(decodeNum(zp, symbolIndexCtx, 0, int32(dict.len()-1)))
			if index >= dict.len() {
				return nil, ErrJb2InvalidSymbolIndex
			}
			wdiff := decodeNum(zp, symbolWidthDiffCtx, -262143, 262142)
			hdiff := decodeNum(zp, symbolHeightDiffCtx, -262143, 262142)
			ref := dict.at(index)
			cbmW := ref.width + wdiff
			cbmH := ref.height + hdiff
			if err := checkSymbolDecodeBudget(zp, cbmW, cbmH, &totalSymPixels, maxTotalSymbolPixels); err != nil {
				return nil, err
			}
			cbm, err := decodeBitmapRef(zp, &refinementBitmapCtx, &refinementBitmapCtxP, cbmW, cbmH, ref, &pool)
			if err != nil {
				return nil, err
			}
			dict.push(cbm.cropAndRecycle(&pool))

		case 9:
			// ignored in dict streams

		case 10:
			length := int(decodeNum(zp, commentLengthCtx, 0, 262142))
			for i := 0; i < length; i++ {
				decodeNum(zp, commentOctetCtx, 0, 255)
			}

		case 11:
			return &Jb2Dict{symbols: dict.intoSymbols()}, nil

		default:
			return nil, ErrJb2UnexpectedDictRecord
		}
	}
}
