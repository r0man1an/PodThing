package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type ratioLayout struct {
	ratio float32
}

func (r *ratioLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	w, h := float32(0), float32(0)
	for _, o := range objects {
		s := o.MinSize()
		w += s.Width
		if s.Height > h {
			h = s.Height
		}
	}
	return fyne.NewSize(w+theme.Padding(), h)
}

func (r *ratioLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 2 {
		return
	}
	pad := theme.Padding()
	leftW := (size.Width - pad) * r.ratio
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(fyne.NewSize(leftW, size.Height))
	objects[1].Move(fyne.NewPos(leftW+pad, 0))
	objects[1].Resize(fyne.NewSize(size.Width-leftW-pad, size.Height))
}

func buildInterface(w fyne.Window) {
	statusLabel  := widget.NewLabel("○ Disconnected")
	statusLabel.TextStyle = fyne.TextStyle{Bold: true}
	genVal       := widget.NewLabel("-")
	firmwareVal  := widget.NewLabel("-")
	serialVal    := widget.NewLabel("-")
	guidVal      := widget.NewLabel("-")
	capacityVal  := widget.NewLabel("-")
	usedVal      := widget.NewLabel("-")
	freeVal      := widget.NewLabel("-")
	contentVal   := widget.NewLabel("-")
	contentTitle := widget.NewLabel("Songs")

	updateDeviceUI := func(info DeviceInfo) {
		if !info.Connected {
			statusLabel.SetText("○ Disconnected")
			genVal.SetText("-")
			firmwareVal.SetText("-")
			serialVal.SetText("-")
			guidVal.SetText("-")
			capacityVal.SetText("-")
			usedVal.SetText("-")
			freeVal.SetText("-")
			contentVal.SetText("-")
			return
		}
		statusLabel.SetText("● Connected")
		genVal.SetText(info.Generation)
		firmwareVal.SetText(info.Firmware)
		serialVal.SetText(info.Serial)
		guidVal.SetText(fmt.Sprintf("%s", info.GUID))
		capacityVal.SetText(fmt.Sprintf("%.1f GB", info.CapacityGB))
		usedVal.SetText(fmt.Sprintf("%.1f GB", info.UsedGB))
		freeVal.SetText(fmt.Sprintf("%.1f GB", info.FreeGB))
	}

	progressLabel := widget.NewLabel("")

	refreshStorage := func(mp string) {
		if mp == "" {
			return
		}
		_, usedGB, freeGB := diskUsage(mp)
		fyne.Do(func() {
			usedVal.SetText(fmt.Sprintf("%.1f GB", usedGB))
			freeVal.SetText(fmt.Sprintf("%.1f GB", freeGB))
			mu.Lock()
			count := countByMediaType(fullTracks, currentMediaType)
			mu.Unlock()
			contentVal.SetText(fmt.Sprintf("%d", count))
		})
	}

	var songList *widget.List
	songList = widget.NewList(
		func() int { return len(filteredIndices) },
		func() fyne.CanvasObject {
			return container.NewHBox(widget.NewCheck("", nil), widget.NewLabel(""))
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			box   := obj.(*fyne.Container)
			check := box.Objects[0].(*widget.Check)
			label := box.Objects[1].(*widget.Label)
			if id >= len(filteredIndices) {
				return
			}
			t := fullTracks[filteredIndices[id]]
			label.SetText(t.Title)
			check.SetChecked(selected[id])
			check.OnChanged = func(v bool) { selected[id] = v }
		},
	)

	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder("Search by title, artist or album...")

	rebuildList := func() {
		filter := strings.ToLower(searchEntry.Text)
		filteredIndices = filteredIndices[:0]
		photoMode := currentMediaType == MediaPhotoLib
		for i, t := range fullTracks {
			if !photoMode && !matchesMediaType(t.Type, currentMediaType) {
				continue
			}
			if filter == "" ||
				strings.Contains(strings.ToLower(t.Title), filter) ||
				strings.Contains(strings.ToLower(t.Artist), filter) ||
				strings.Contains(strings.ToLower(t.Album), filter) {
				filteredIndices = append(filteredIndices, i)
			}
		}
		for k := range selected {
			delete(selected, k)
		}
		songList.Refresh()
	}

	searchEntry.OnChanged = func(string) { rebuildList() }

	refreshTracks := func(mp string) {
		var tracks []TrackInfo
		if mp != "" {
			if currentMediaType == MediaPhotoLib {
				tracks = fetchPhotosInfo(mp)
			} else {
				tracks = fetchTracksInfo(mp)
			}
		}
		fyne.Do(func() {
			mu.Lock()
			fullTracks = tracks
			mu.Unlock()
			rebuildList()
			if mp != "" {
				count := countByMediaType(tracks, currentMediaType)
				contentVal.SetText(fmt.Sprintf("%d", count))
			}
		})
	}

	toggleBtn    := widget.NewButton("Connect", nil)
	addBtn       := widget.NewButtonWithIcon("Add", theme.FolderOpenIcon(), nil)
	addFolderBtn := widget.NewButtonWithIcon("Add Folder", theme.FolderIcon(), nil)
	deleteBtn    := widget.NewButtonWithIcon("Delete Selected", theme.DeleteIcon(), nil)
	deleteBtn.Importance = widget.DangerImportance

	mediaTypeDropdown := widget.NewSelect(
		[]string{"Music/Songs", "Podcasts", "Videos", "Photos"},
		func(s string) {
			for _, mt := range mediaTypes {
				if mt.Name == s {
					currentMediaType = mt.Value
					contentTitle.SetText(mt.Label)
					mu.Lock()
					mp := currentMountpoint
					mu.Unlock()
					if mp == "" {
						rebuildList()
						return
					}
					go refreshTracks(mp)
					break
				}
			}
		},
	)
	mediaTypeDropdown.Selected = "Music/Songs"

	applyCapabilities := func(info DeviceInfo) {
		var opts []string
		for _, mt := range mediaTypes {
			if info.Connected &&
				((mt.Value == MediaVideo && !info.Video) ||
					(mt.Value == MediaPhotoLib && !info.Photo) ||
					(mt.Value == MediaPodcast && !info.Podcast)) {
				continue
			}
			opts = append(opts, mt.Name)
		}
		mediaTypeDropdown.SetOptions(opts)
		mediaTypeDropdown.SetSelected("Music/Songs")
	}

	setBusy := func(b bool) {
		if b {
			addBtn.Disable()
			addFolderBtn.Disable()
			deleteBtn.Disable()
			toggleBtn.Disable()
			mediaTypeDropdown.Disable()
		} else {
			addBtn.Enable()
			addFolderBtn.Enable()
			deleteBtn.Enable()
			toggleBtn.Enable()
			mediaTypeDropdown.Enable()
			progressLabel.SetText("")
		}
	}

	runBatch := func(mp string, paths []string, op string) {
		total := len(paths)
		errs := doAddBatch(mp, paths, func(idx int) {
			fyne.Do(func() {
				progressLabel.SetText(fmt.Sprintf("%s %d/%d", op, idx, total))
			})
		}, func() {
			fyne.Do(func() {
				progressLabel.SetText("Writing database...")
			})
		})
		go refreshStorage(mp)
		refreshTracks(mp)
		fyne.Do(func() {
			setBusy(false)
			if len(errs) > 0 {
				dialog.ShowError(fmt.Errorf("%s", strings.Join(errs, "\n")), w)
			}
		})
	}

	toggleBtn.OnTapped = func() {
		if toggleBtn.Text == "Connect" {
			mp := detectMountpoint()
			if mp == "" {
				dialog.ShowError(fmt.Errorf("no iPod found under /run/media"), w)
				return
			}
			mu.Lock()
			currentMountpoint = mp
			mu.Unlock()
			info := fetchDeviceInfo(mp)
			updateDeviceUI(info)
			applyCapabilities(info)
			if info.Connected {
				toggleBtn.SetText("Disconnect")
				setBusy(true)
				go func() {
					refreshTracks(mp)
					fyne.Do(func() { setBusy(false) })
				}()
			}
		} else {
			mu.Lock()
			currentMountpoint = ""
			mu.Unlock()
			updateDeviceUI(DeviceInfo{})
			applyCapabilities(DeviceInfo{})
			go refreshTracks("")
			toggleBtn.SetText("Connect")
		}
	}

	addBtn.OnTapped = func() {
		mu.Lock()
		mp := currentMountpoint
		mt := getCurrentMediaTypeInfo()
		mu.Unlock()
		if mp == "" {
			dialog.ShowError(fmt.Errorf("no iPod connected"), w)
			return
		}
		fd := dialog.NewFileOpen(func(uc fyne.URIReadCloser, err error) {
			if err != nil || uc == nil {
				return
			}
			defer uc.Close()
			path := uc.URI().Path()
			setBusy(true)
			go runBatch(mp, []string{path}, "Copying")
		}, w)
		fd.SetFilter(storage.NewExtensionFileFilter(mt.Exts))
		fd.Show()
	}

	addFolderBtn.OnTapped = func() {
		mu.Lock()
		mp := currentMountpoint
		mt := getCurrentMediaTypeInfo()
		mu.Unlock()
		if mp == "" {
			dialog.ShowError(fmt.Errorf("no iPod connected"), w)
			return
		}
		fd := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			var paths []string
			filepath.WalkDir(uri.Path(), func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && isFileType(p, mt.Exts) {
					paths = append(paths, p)
				}
				return nil
			})
			if len(paths) == 0 {
				dialog.ShowInformation("No files", fmt.Sprintf("No %s files found.", mt.Name), w)
				return
			}
			dialog.ShowConfirm("Add folder",
				fmt.Sprintf("Add %d file(s) to iPod?", len(paths)),
				func(ok bool) {
					if !ok {
						return
					}
					setBusy(true)
					go runBatch(mp, paths, "Copying")
				}, w)
		}, w)
		fd.Show()
	}

	deleteBtn.OnTapped = func() {
		mu.Lock()
		mp := currentMountpoint
		mu.Unlock()
		if mp == "" {
			dialog.ShowError(fmt.Errorf("no iPod connected"), w)
			return
		}
		type item struct {
			id    int
			title string
		}
		var items []item
		for i, checked := range selected {
			if checked && i < len(filteredIndices) {
				t := fullTracks[filteredIndices[i]]
				items = append(items, item{t.ID, t.Title})
			}
		}
		if len(items) == 0 {
			dialog.ShowInformation("Nothing selected", "Check at least one item to delete.", w)
			return
		}
		dialog.ShowConfirm("Delete items",
			fmt.Sprintf("Permanently delete %d item(s)?", len(items)),
			func(ok bool) {
				if !ok {
					return
				}
				titles := make([]string, len(items))
				ids    := make([]int, len(items))
				for i, it := range items {
					titles[i] = it.title
					ids[i]    = it.id
				}
				setBusy(true)
				go func() {
					total := len(ids)
					var errs []string
					for i, id := range ids {
						idx := i + 1
						fyne.Do(func() {
							progressLabel.SetText(fmt.Sprintf("Deleting %d / %d", idx, total))
						})
						if err := doDeleteCurrent(mp, id); err != nil {
							errs = append(errs, fmt.Sprintf("%s: %v", titles[i], err))
						}
					}
					go refreshStorage(mp)
					refreshTracks(mp)
					fyne.Do(func() {
						setBusy(false)
						if len(errs) > 0 {
							dialog.ShowError(fmt.Errorf("%s", strings.Join(errs, "\n")), w)
						}
					})
				}()
			}, w)
	}

	selectAllBtn := widget.NewButton("Select All", func() {
		for i := range filteredIndices {
			selected[i] = true
		}
		songList.Refresh()
	})

	selectNoneBtn := widget.NewButton("Select None", func() {
		for k := range selected {
			delete(selected, k)
		}
		songList.Refresh()
	})

	infoForm := container.New(layout.NewFormLayout(),
		widget.NewLabel("Gen"),      genVal,
		widget.NewLabel("Firmware"), firmwareVal,
		widget.NewLabel("Serial"),   serialVal,
		widget.NewLabel("GUID"),     guidVal,
		widget.NewLabel("Capacity"), capacityVal,
		widget.NewLabel("Used"),     usedVal,
		widget.NewLabel("Free"),     freeVal,
		contentTitle,                contentVal,
	)

	leftPanel := container.NewBorder(
		container.NewVBox(statusLabel, toggleBtn, widget.NewSeparator(), infoForm),
		container.NewPadded(container.NewVBox(addBtn, addFolderBtn)),
		nil, nil,
	)

	rightPanel := container.NewBorder(
		container.New(&ratioLayout{ratio: 0.75}, searchEntry, mediaTypeDropdown),
		container.NewPadded(container.New(
			layout.NewHBoxLayout(),
			deleteBtn, selectAllBtn, selectNoneBtn,
			layout.NewSpacer(),
			progressLabel,
		)),
		nil, nil,
		songList,
	)

	hsplit := container.NewHSplit(leftPanel, rightPanel)
	hsplit.SetOffset(0.30)
	w.SetContent(hsplit)

	go func() {
		mp := detectMountpoint()
		if mp == "" {
			return
		}
		info := fetchDeviceInfo(mp)
		if !info.Connected {
			return
		}
		fyne.Do(func() {
			mu.Lock()
			currentMountpoint = mp
			mu.Unlock()
			updateDeviceUI(info)
			applyCapabilities(info)
			toggleBtn.SetText("Disconnect")
			setBusy(true)
		})
		refreshTracks(mp)
		fyne.Do(func() { setBusy(false) })
	}()
}
