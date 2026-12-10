package main

/*
#cgo pkg-config: libgpod-1.0 glib-2.0
#include <gpod/itdb.h>
#include <glib.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

typedef struct {
	char   *model;
	char   *guid;
	char   *modelnum;
	guint64 capacity;
	int     track_count;
	int     connected;
	int     video;
	int     photo;
	int     podcast;
	char   *generation;
	char   *firmware;
	char   *serial;
} DeviceInfo;

typedef struct {
	char   *title;
	char   *artist;
	char   *album;
	int     id;
	guint32 mediatype;
} TrackInfo;

static int has_storage_info() {
#ifdef ITDB_DEVICE_GET_STORAGE_INFO
	return 1;
#else
	return 0;
#endif
}

DeviceInfo get_device_info(const char *mountpoint) {
	DeviceInfo info = {0};
	GError *err = NULL;
	Itdb_iTunesDB *itdb = itdb_parse(mountpoint, &err);
	if (!itdb) {
		if (err) g_error_free(err);
		return info;
	}
	info.connected   = 1;
	info.track_count = itdb_tracks_number(itdb);
	Itdb_Device *dev = itdb->device;
	if (dev) {

	info.video    = itdb_device_supports_video(dev);
	info.photo    = itdb_device_supports_photo(dev);
	info.podcast  = itdb_device_supports_podcast(dev);

		const Itdb_IpodInfo *ipod_info = itdb_device_get_ipod_info(dev);
		if (ipod_info) {
			info.model    = g_strdup(itdb_info_get_ipod_model_name_string(ipod_info->ipod_model));
			info.generation = g_strdup(itdb_info_get_ipod_generation_string(ipod_info->ipod_generation));
			info.capacity = (guint64)(ipod_info->capacity * 1024 * 1024 * 1024);
		}
		info.guid     = g_strdup(itdb_device_get_sysinfo(dev, "FirewireGuid"));
		info.modelnum = g_strdup(itdb_device_get_sysinfo(dev, "ModelNumStr"));
		info.firmware = itdb_device_get_sysinfo(dev, "visibleBuildID");
		info.serial   = itdb_device_get_sysinfo(dev, "pszSerialNumber");
#ifdef ITDB_DEVICE_GET_STORAGE_INFO
		double cap_bytes = 0, free_bytes = 0;
		itdb_device_get_storage_info(dev, &cap_bytes, &free_bytes);
		if (cap_bytes > 0)
			info.capacity = (guint64)cap_bytes;
#endif
	}
	itdb_free(itdb);
	return info;
}

void free_device_info(DeviceInfo *info) {
	if (info->model)    g_free(info->model);
	if (info->guid)     g_free(info->guid);
	if (info->modelnum) g_free(info->modelnum);
	if (info->generation) g_free(info->generation);
	if (info->firmware)   g_free(info->firmware);
	if (info->serial)     g_free(info->serial);
}

TrackInfo *get_tracks_info(const char *mountpoint, int *out_count) {
	GError *err = NULL;
	Itdb_iTunesDB *itdb = itdb_parse(mountpoint, &err);
	if (!itdb) {
		if (err) g_error_free(err);
		*out_count = 0;
		return NULL;
	}
	int count = itdb_tracks_number(itdb);
	TrackInfo *infos = (TrackInfo *)malloc(sizeof(TrackInfo) * count);
	int i = 0;
	GList *tl = itdb->tracks;
	while (tl) {
		Itdb_Track *t = (Itdb_Track *)tl->data;
		infos[i].title  = g_strdup((t->title  && strlen(t->title))  ? t->title  : "Unknown Title");
		infos[i].artist = g_strdup((t->artist && strlen(t->artist)) ? t->artist : "Unknown Artist");
		infos[i].album  = g_strdup((t->album  && strlen(t->album))  ? t->album  : "Unknown Album");
		infos[i].id     = t->id;
		infos[i].mediatype = t->mediatype;
		i++;
		tl = tl->next;
	}
	*out_count = count;
	itdb_free(itdb);
	return infos;
}

void free_tracks_info(TrackInfo *infos, int count) {
	if (!infos) return;
	for (int i = 0; i < count; i++) {
		g_free(infos[i].title);
		g_free(infos[i].artist);
		g_free(infos[i].album);
	}
	free(infos);
}

int add_track(const char *mountpoint, const char *file_path, guint32 mediatype) {
	GError *err = NULL;
	Itdb_iTunesDB *itdb = itdb_parse(mountpoint, &err);
	if (!itdb) {
		if (err) { g_printerr("parse failed: %s\n", err->message); g_error_free(err); }
		return -1;
	}
	Itdb_Track *track = itdb_track_new();
	track->mediatype = mediatype;
	char *base = g_path_get_basename(file_path);
	char *dot  = strrchr(base, '.');
	if (dot) *dot = '\0';
	track->title  = g_strdup(base);
	track->artist = g_strdup("Unknown Artist");
	track->album  = g_strdup("Unknown Album");
	g_free(base);
	itdb_track_add(itdb, track, -1);
	Itdb_Playlist *mpl = itdb_playlist_mpl(itdb);
	if (mpl) itdb_playlist_add_track(mpl, track, -1);
	if (mediatype == 0x00000004) {
		Itdb_Playlist *pod = itdb_playlist_podcasts(itdb);
		if (!pod) {
			pod = itdb_playlist_new("Podcasts", FALSE);
			itdb_playlist_set_podcasts(pod);
			itdb_playlist_add(itdb, pod, -1);
		}
		itdb_playlist_add_track(pod, track, -1);
		track->skip_when_shuffling        = 0x01;
		track->remember_playback_position = 0x01;
		track->mark_unplayed              = 0x02;
		track->flag4                      = 0x01;
	}
	if (!itdb_cp_track_to_ipod(track, (char *)file_path, &err)) {
		if (err) { g_printerr("cp failed: %s\n", err->message); g_error_free(err); }
		itdb_free(itdb);
		return -2;
	}
	if (!itdb_write(itdb, &err)) {
		if (err) { g_printerr("write failed: %s\n", err->message); g_error_free(err); }
		itdb_free(itdb);
		return -3;
	}
	itdb_free(itdb);
	return 0;
}

Itdb_iTunesDB *db_open(const char *mountpoint) {
	GError *err = NULL;
	Itdb_iTunesDB *itdb = itdb_parse(mountpoint, &err);
	if (!itdb && err) { g_printerr("parse failed: %s\n", err->message); g_error_free(err); }
	return itdb;
}

int db_add_track(Itdb_iTunesDB *itdb, const char *file_path, guint32 mediatype) {
	GError *err = NULL;
	Itdb_Track *track = itdb_track_new();
	track->mediatype = mediatype;
	char *base = g_path_get_basename(file_path);
	char *dot  = strrchr(base, '.');
	if (dot) *dot = '\0';
	track->title  = g_strdup(base);
	track->artist = g_strdup("Unknown Artist");
	track->album  = g_strdup("Unknown Album");
	g_free(base);
	if (mediatype == 0x00000004) {
		track->skip_when_shuffling        = 0x01;
		track->remember_playback_position = 0x01;
		track->mark_unplayed              = 0x02;
		track->flag4                      = 0x01;
	}
	itdb_track_add(itdb, track, -1);
	if (!itdb_cp_track_to_ipod(track, (char *)file_path, &err)) {
		if (err) { g_printerr("cp failed: %s\n", err->message); g_error_free(err); }
		itdb_track_remove(track);
		return -2;
	}
	Itdb_Playlist *mpl = itdb_playlist_mpl(itdb);
	if (mpl) itdb_playlist_add_track(mpl, track, -1);
	if (mediatype == 0x00000004) {
		Itdb_Playlist *pod = itdb_playlist_podcasts(itdb);
		if (!pod) {
			pod = itdb_playlist_new("Podcasts", FALSE);
			itdb_playlist_set_podcasts(pod);
			itdb_playlist_add(itdb, pod, -1);
		}
		itdb_playlist_add_track(pod, track, -1);
	}
	return 0;
}

int db_write(Itdb_iTunesDB *itdb) {
	GError *err = NULL;
	if (!itdb_write(itdb, &err)) {
		if (err) { g_printerr("write failed: %s\n", err->message); g_error_free(err); }
		return -3;
	}
	return 0;
}

void db_close(Itdb_iTunesDB *itdb) {
	if (itdb) itdb_free(itdb);
}

int delete_track_by_id(const char *mountpoint, int track_id) {
	GError *err = NULL;
	Itdb_iTunesDB *itdb = itdb_parse(mountpoint, &err);
	if (!itdb) {
		if (err) g_error_free(err);
		return -1;
	}
	Itdb_Track *track = itdb_track_by_id(itdb, (guint32)track_id);
	if (!track) {
		itdb_free(itdb);
		return -2;
	}
	char *ipod_path = itdb_filename_on_ipod(track);
	GList *pl = itdb->playlists;
	while (pl) {
		Itdb_Playlist *p = (Itdb_Playlist *)pl->data;
		if (itdb_playlist_contains_track(p, track))
			itdb_playlist_remove_track(p, track);
		pl = pl->next;
	}
	itdb_track_remove(track);
	if (!itdb_write(itdb, &err)) {
		if (err) { g_printerr("write failed: %s\n", err->message); g_error_free(err); }
		g_free(ipod_path);
		itdb_free(itdb);
		return -3;
	}
	if (ipod_path) {
		if (remove(ipod_path) != 0)
			g_printerr("warning: could not delete file %s\n", ipod_path);
		g_free(ipod_path);
	}
	itdb_free(itdb);
	return 0;
}

typedef struct {
	char *name;
	int   id;
} PhotoInfo;

int get_photos_count(const char *mountpoint) {
	GError *err = NULL;
	Itdb_PhotoDB *db = itdb_photodb_parse(mountpoint, &err);
	if (!db) {
		if (err) g_error_free(err);
		return 0;
	}
	int count = 0;
	GList *l = db->photos;
	while (l) { count++; l = l->next; }
	itdb_photodb_free(db);
	return count;
}

PhotoInfo *get_photos_info(const char *mountpoint, int *out_count) {
	GError *err = NULL;
	Itdb_PhotoDB *db = itdb_photodb_parse(mountpoint, &err);
	if (!db) {
		if (err) g_error_free(err);
		*out_count = 0;
		return NULL;
	}
	int count = 0;
	GList *l = db->photos;
	while (l) { count++; l = l->next; }
	PhotoInfo *infos = (PhotoInfo *)malloc(sizeof(PhotoInfo) * (count > 0 ? count : 1));
	int i = 0;
	l = db->photos;
	while (l) {
		Itdb_Artwork *art = (Itdb_Artwork *)l->data;
		char buf[64];
		snprintf(buf, sizeof(buf), "Photo %d", art->id);
		infos[i].name = g_strdup(buf);
		infos[i].id   = art->id;
		i++;
		l = l->next;
	}
	*out_count = count;
	itdb_photodb_free(db);
	return infos;
}

void free_photos_info(PhotoInfo *infos, int count) {
	if (!infos) return;
	for (int i = 0; i < count; i++)
		g_free(infos[i].name);
	free(infos);
}

int add_photo(const char *mountpoint, const char *file_path) {
	GError *err = NULL;
	Itdb_PhotoDB *db = itdb_photodb_parse(mountpoint, &err);
	if (!db) {
		if (err) { g_error_free(err); err = NULL; }
		db = itdb_photodb_create(mountpoint);
		if (!db) return -1;
	}
	Itdb_Artwork *art = itdb_photodb_add_photo(db, file_path, -1, 0, &err);
	if (!art) {
		if (err) { g_printerr("add photo failed: %s\n", err->message); g_error_free(err); }
		itdb_photodb_free(db);
		return -2;
	}
	Itdb_PhotoAlbum *album = itdb_photodb_photoalbum_by_name(db, NULL);
	if (album) itdb_photodb_photoalbum_add_photo(db, album, art, -1);
	if (!itdb_photodb_write(db, &err)) {
		if (err) { g_printerr("photo write failed: %s\n", err->message); g_error_free(err); }
		itdb_photodb_free(db);
		return -3;
	}
	itdb_photodb_free(db);
	return 0;
}

Itdb_PhotoDB *photo_db_open(const char *mountpoint) {
	GError *err = NULL;
	Itdb_PhotoDB *db = itdb_photodb_parse(mountpoint, &err);
	if (!db) {
		if (err) { g_error_free(err); err = NULL; }
		db = itdb_photodb_create(mountpoint);
	}
	return db;
}

int photo_db_add(Itdb_PhotoDB *db, const char *file_path) {
	GError *err = NULL;
	Itdb_Artwork *art = itdb_photodb_add_photo(db, file_path, -1, 0, &err);
	if (!art) {
		if (err) { g_printerr("add photo failed: %s\n", err->message); g_error_free(err); }
		return -2;
	}
	Itdb_PhotoAlbum *album = itdb_photodb_photoalbum_by_name(db, NULL);
	if (album) itdb_photodb_photoalbum_add_photo(db, album, art, -1);
	return 0;
}

int photo_db_write(Itdb_PhotoDB *db) {
	GError *err = NULL;
	if (!itdb_photodb_write(db, &err)) {
		if (err) { g_printerr("photo write failed: %s\n", err->message); g_error_free(err); }
		return -3;
	}
	return 0;
}

void photo_db_close(Itdb_PhotoDB *db) {
	if (db) itdb_photodb_free(db);
}

int delete_photo_by_id(const char *mountpoint, int photo_id) {
	GError *err = NULL;
	Itdb_PhotoDB *db = itdb_photodb_parse(mountpoint, &err);
	if (!db) {
		if (err) g_error_free(err);
		return -1;
	}
	Itdb_Artwork *found = NULL;
	GList *l = db->photos;
	while (l) {
		Itdb_Artwork *art = (Itdb_Artwork *)l->data;
		if (art->id == (guint32)photo_id) { found = art; break; }
		l = l->next;
	}
	if (!found) {
		itdb_photodb_free(db);
		return -2;
	}
	itdb_photodb_remove_photo(db, NULL, found);
	if (!itdb_photodb_write(db, &err)) {
		if (err) { g_printerr("photo write failed: %s\n", err->message); g_error_free(err); }
		itdb_photodb_free(db);
		return -3;
	}
	itdb_photodb_free(db);
	return 0;
}
*/
import "C"

import (
	"flag"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

const (
	MediaMusic    = 0x00000001
	MediaVideo    = 0x00000002
	MediaPodcast  = 0x00000004
	MediaPhotoLib = 0x00020000

	MediaMusicVideo = 0x00000020
	MediaTVShow     = 0x00000040
)

type TrackInfo struct {
	Title  string
	Artist string
	Album  string
	ID     int
	Type   uint32
}

type DeviceInfo struct {
	Connected  bool
	Model      string
	GUID       string
	ModelNum   string
	CapacityGB float64
	UsedGB     float64
	FreeGB     float64
	TrackCount int
	Video      bool
	Photo      bool
	Podcast    bool
	Generation string
	Firmware   string
	Serial     string
}

type MediaTypeInfo struct {
	Name  string
	Label string
	Value uint32
	Exts  []string
}

var (
	mu                sync.Mutex
	currentMountpoint string
	fullTracks        []TrackInfo
	filteredIndices   []int
	selected          = make(map[int]bool)
	currentMediaType  uint32 = MediaMusic
	demoMode          bool

	mediaTypes = []MediaTypeInfo{
		{Name: "Music/Songs", Label: "Songs", Value: MediaMusic, Exts: []string{".mp3", ".aac", ".m4a", ".flac", ".ogg", ".wav"}},
		{Name: "Podcasts", Label: "Podcasts", Value: MediaPodcast, Exts: []string{".mp3", ".aac", ".m4a", ".flac", ".ogg", ".wav"}},
		{Name: "Videos", Label: "Videos", Value: MediaVideo, Exts: []string{".mp4", ".m4v", ".mov", ".avi", ".mkv", ".flv", ".wmv"}},
		{Name: "Photos", Label: "Photos", Value: MediaPhotoLib, Exts: []string{".jpg", ".jpeg", ".png", ".gif", ".bmp", ".tiff"}},
	}
)

func detectMountpoint() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	base := filepath.Join("/run/media", u.Username)
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		candidate := filepath.Join(base, e.Name())
		if _, err := os.Stat(filepath.Join(candidate, "iPod_Control")); err == nil {
			return candidate
		}
	}
	return ""
}

func diskUsage(mp string) (capGB, usedGB, freeGB float64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(mp, &stat); err != nil {
		return 0, 0, 0
	}
	gb    := 1024.0 * 1024.0 * 1024.0
	cap_  := float64(stat.Blocks) * float64(stat.Bsize)
	avail := float64(stat.Bavail) * float64(stat.Bsize)
	return cap_ / gb, (cap_ - avail) / gb, avail / gb
}

func isFileType(path string, exts []string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

func getCurrentMediaTypeInfo() MediaTypeInfo {
	for _, mt := range mediaTypes {
		if mt.Value == currentMediaType {
			return mt
		}
	}
	return mediaTypes[0]
}

func matchesMediaType(t uint32, cat uint32) bool {
	switch cat {
	case MediaPodcast:
		return t&MediaPodcast != 0
	case MediaVideo:
		return t&(MediaVideo|MediaMusicVideo|MediaTVShow) != 0
	case MediaMusic:
		return t&MediaPodcast == 0 &&
			t&(MediaVideo|MediaMusicVideo|MediaTVShow) == 0
	}
	return false
}

func fetchDeviceInfo(mp string) DeviceInfo {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	raw := C.get_device_info(cMp)
	defer C.free_device_info(&raw)
	if raw.connected == 0 {
		return DeviceInfo{}
	}
	strOr := func(p *C.char, def string) string {
		if p != nil {
			return C.GoString(p)
		}
		return def
	}
	capGB, usedGB, freeGB := diskUsage(mp)
	if C.has_storage_info() == 1 {
		capGB = float64(raw.capacity) / (1024 * 1024 * 1024)
	}
	info := DeviceInfo{
		Connected:  true,
		Model:      strOr(raw.model, "Unknown"),
		GUID:       strOr(raw.guid, "-"),
		ModelNum:   strOr(raw.modelnum, "-"),
		CapacityGB: capGB,
		UsedGB:     usedGB,
		FreeGB:     freeGB,
		TrackCount: int(raw.track_count),
		Video:      raw.video != 0,
		Photo:      raw.photo != 0,
		Podcast:    raw.podcast != 0,
		Generation: strOr(raw.generation, "Unknown"),
		Firmware:   strOr(raw.firmware, "-"),
		Serial:     strOr(raw.serial, "-"),
	}
	if demoMode {
		info.Serial = "DEMO"
		info.GUID   = "DEMO"
	}
	return info
}

func fetchTracksInfo(mp string) []TrackInfo {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	var count C.int
	raw := C.get_tracks_info(cMp, &count)
	if raw == nil {
		return nil
	}
	defer C.free_tracks_info(raw, count)
	type cTrack struct {
		title     *C.char
		artist    *C.char
		album     *C.char
		id        C.int
		mediatype C.guint32
	}
	slice := unsafe.Slice((*cTrack)(unsafe.Pointer(raw)), int(count))
	tracks := make([]TrackInfo, int(count))
	for i, t := range slice {
		tracks[i] = TrackInfo{
			Title:  C.GoString(t.title),
			Artist: C.GoString(t.artist),
			Album:  C.GoString(t.album),
			ID:     int(t.id),
			Type:   uint32(t.mediatype),
		}
	}
	return tracks
}

func fetchPhotosInfo(mp string) []TrackInfo {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	var count C.int
	raw := C.get_photos_info(cMp, &count)
	if raw == nil {
		return nil
	}
	defer C.free_photos_info(raw, count)
	type cPhoto struct {
		name *C.char
		id   C.int
	}
	slice := unsafe.Slice((*cPhoto)(unsafe.Pointer(raw)), int(count))
	photos := make([]TrackInfo, int(count))
	for i, p := range slice {
		photos[i] = TrackInfo{
			Title:  C.GoString(p.name),
			Artist: "",
			Album:  "",
			ID:     int(p.id),
			Type:   MediaPhotoLib,
		}
	}
	return photos
}

func doAddTrack(mp, path string) error {
	cMp   := C.CString(mp)
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cMp))
	defer C.free(unsafe.Pointer(cPath))
	if ret := C.add_track(cMp, cPath, C.guint32(currentMediaType)); ret != 0 {
		return fmt.Errorf("code %d", int(ret))
	}
	return nil
}

func doAddBatch(mp string, paths []string, progress func(int), writing func()) []string {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	var errs []string
	added := 0
	if currentMediaType == MediaPhotoLib {
		db := C.photo_db_open(cMp)
		if db == nil {
			return []string{"could not open photo database"}
		}
		defer C.photo_db_close(db)
		for i, p := range paths {
			progress(i + 1)
			cPath := C.CString(p)
			ret := C.photo_db_add(db, cPath)
			C.free(unsafe.Pointer(cPath))
			if ret != 0 {
				errs = append(errs, fmt.Sprintf("%s: code %d", filepath.Base(p), int(ret)))
				continue
			}
			added++
		}
		if added > 0 {
			writing()
			if ret := C.photo_db_write(db); ret != 0 {
				errs = append(errs, fmt.Sprintf("photo database write: code %d", int(ret)))
			}
		}
		return errs
	}
	db := C.db_open(cMp)
	if db == nil {
		return []string{"could not open iTunesDB"}
	}
	defer C.db_close(db)
	for i, p := range paths {
		progress(i + 1)
		cPath := C.CString(p)
		ret := C.db_add_track(db, cPath, C.guint32(currentMediaType))
		C.free(unsafe.Pointer(cPath))
		if ret != 0 {
			errs = append(errs, fmt.Sprintf("%s: code %d", filepath.Base(p), int(ret)))
			continue
		}
		added++
	}
	if added > 0 {
		writing()
		if ret := C.db_write(db); ret != 0 {
			errs = append(errs, fmt.Sprintf("iTunesDB write: code %d", int(ret)))
		}
	}
	return errs
}

func doDeleteTrack(mp string, id int) error {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	if ret := C.delete_track_by_id(cMp, C.int(id)); ret != 0 {
		return fmt.Errorf("code %d", int(ret))
	}
	return nil
}

func doAddPhoto(mp, path string) error {
	cMp   := C.CString(mp)
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cMp))
	defer C.free(unsafe.Pointer(cPath))
	if ret := C.add_photo(cMp, cPath); ret != 0 {
		return fmt.Errorf("code %d", int(ret))
	}
	return nil
}

func doDeletePhoto(mp string, id int) error {
	cMp := C.CString(mp)
	defer C.free(unsafe.Pointer(cMp))
	if ret := C.delete_photo_by_id(cMp, C.int(id)); ret != 0 {
		return fmt.Errorf("code %d", int(ret))
	}
	return nil
}

func doAddCurrent(mp, path string) error {
	if currentMediaType == MediaPhotoLib {
		return doAddPhoto(mp, path)
	}
	return doAddTrack(mp, path)
}

func doDeleteCurrent(mp string, id int) error {
	if currentMediaType == MediaPhotoLib {
		return doDeletePhoto(mp, id)
	}
	return doDeleteTrack(mp, id)
}

func countByMediaType(tracks []TrackInfo, mediaType uint32) int {
	if mediaType == MediaPhotoLib {
		return len(tracks)
	}
	count := 0
	for _, t := range tracks {
		if matchesMediaType(t.Type, mediaType) {
			count++
		}
	}
	return count
}

func main() {
	flag.BoolVar(&demoMode, "demo", false, "hide serial number and GUID")
	flag.Parse()
	a := app.NewWithID("com.fcnst.podthing")
	app.SetMetadata(fyne.AppMetadata{
		ID:         "com.fcnst.podthing",
		Name:       "PodThing",
		Version:    "0.0.2",
		Build:      1,
		Migrations: map[string]bool{"fyneDo": true},
	})
	w := a.NewWindow("PodThing - Alpha")
	w.Resize(fyne.NewSize(800, 500))
	w.CenterOnScreen()

	buildInterface(w)

	w.ShowAndRun()
}
