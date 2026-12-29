package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
)

type NavPageData struct {
	Hotel     models.Hotel
	Preview   bool
	Guide     *catalog.Guide
	Guides    []catalog.Guide
	LoggedIn  bool
	IsHost    bool
	UserEmail string
	UserRole  models.UserRole
}

type RoomsPageData struct {
	NavPageData
	Rooms []models.Room
}

type RoomDetailPageData struct {
	NavPageData
	Room models.Room
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func renderToFile(tmplName, outPath string, data any) error {
	tmpl, err := template.ParseFiles(filepath.Join("web", "templates", tmplName))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return tmpl.Execute(f, data)
}

func main() {
	outDir := os.Getenv("PREVIEW_OUTPUT")
	if outDir == "" {
		outDir = "dist"
	}

	if err := copyDir(filepath.Join("web", "static"), filepath.Join(outDir, "static")); err != nil {
		log.Fatal(err)
	}

	nav := NavPageData{Hotel: catalog.Hotel(), Preview: true, Guides: catalog.Guides()}
	for _, guide := range nav.Guides {
		page := nav
		page.Guide = &guide
		if err := renderToFile("city.html", filepath.Join(outDir, "city", guide.Slug, "index.html"), page); err != nil {
			log.Fatal(err)
		}
	}
	rooms := catalog.DefaultRooms()
	for i := range rooms {
		booking.HydrateRoomPresentation(&rooms[i])
		if rooms[i].ID == 0 {
			rooms[i].ID = uint(i + 1)
		}
	}

	if err := renderToFile("index.html", filepath.Join(outDir, "index.html"), nav); err != nil {
		log.Fatal(err)
	}

	if err := renderToFile("rooms.html", filepath.Join(outDir, "rooms", "index.html"), RoomsPageData{
		NavPageData: nav,
		Rooms:       rooms,
	}); err != nil {
		log.Fatal(err)
	}

	if err := renderToFile("contact.html", filepath.Join(outDir, "contact", "index.html"), nav); err != nil {
		log.Fatal(err)
	}

	if err := renderToFile("city.html", filepath.Join(outDir, "city", "index.html"), nav); err != nil {
		log.Fatal(err)
	}

	for _, rm := range rooms {
		detailOut := filepath.Join(outDir, "rooms", rm.Slug, "index.html")
		if err := renderToFile("room_detail.html", detailOut, RoomDetailPageData{
			NavPageData: nav,
			Room:        rm,
		}); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println("Generated static preview in", outDir)
}
