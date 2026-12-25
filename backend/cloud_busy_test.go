package main

import (
	"context"
	"path/filepath"
	"testing"
)

// Поки копію відправляють (тут або на іншому ПК), з неї не створюють збірок і її не прибирають.
func TestCloudBusyCopyIsNotInstalled(t *testing.T) {
	pc, laptop, _ := twoPCs(t, map[string]string{"config/a": "1"})
	link, _ := pc.loadLink("pack", "x")
	busy := func(a *App) string {
		t.Helper()
		list, err := a.CloudList("")
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		return list[0].Busy
	}
	marks := pc.newBusyMarks()
	marks.mark(context.Background(), "pack", "x", link.Account)
	if busy(laptop) == "" {
		t.Fatal("інший ПК не бачить, що копія зайнята")
	}
	if _, err := laptop.CloudInstall("", link.CloudID, ""); err == nil {
		t.Fatal("збірку створено з неповної копії")
	}
	if err := laptop.CloudDelete("", link.CloudID); err == nil {
		t.Fatal("зайняту копію прибрано")
	}
	marks.clear()
	if b := busy(laptop); b != "" {
		t.Fatal("позначка лишилась:", b)
	}

	_, done, err := startJob("pack/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pc.CloudInstall("", link.CloudID, ""); err == nil {
		t.Fatal("цей ПК створив збірку під час власного відправлення")
	}
	if _, err := pc.DuplicatePack(DuplicatePackRequest{SourcePackID: "x", NewName: "Копія"}); err == nil {
		t.Fatal("збірку продубльовано під час синхронізації")
	}
	if _, err := pc.createVariantNow(CreateVariantRequest{Parent: "x", Label: "Варіант"}); err == nil {
		t.Fatal("варіант створено під час синхронізації")
	}
	done()

	_, done, err = startJob("install/" + link.CloudID)
	if err != nil {
		t.Fatal(err)
	}
	if err := pc.CloudPushStart([]CloudPushRequest{{Kind: "pack", ID: "x", Included: []string{"config"}}}); err == nil {
		t.Fatal("копію змінено, поки з неї створюється збірка")
	}
	done()

	// Після черги позначки немає, а все знову дозволено.
	put(t, filepath.Join(pc.gameDir("x"), "config", "a"), "2")
	if err := pc.CloudPushStart([]CloudPushRequest{{Kind: "pack", ID: "x", Account: link.Account, Included: []string{"config"}}}); err != nil {
		t.Fatal(err)
	}
	waitCloudIdle(t, "x")
	if b := busy(laptop); b != "" {
		t.Fatal("після відправлення копія лишилась зайнятою:", b)
	}
	if _, err := laptop.CloudInstall("", link.CloudID, ""); err != nil {
		t.Fatal(err)
	}
	// Власна позначка після збою лаунчера не блокує його самого.
	repo, _, _ := pc.cloudRepo(context.Background(), "")
	if err := repo.SetBusy(context.Background(), link.CloudID, pc.busyDevice()); err != nil {
		t.Fatal(err)
	}
	if b := busy(pc); b != "" {
		t.Fatal("власна стара позначка блокує", b)
	}
	if err := repo.ClearBusy(context.Background(), link.CloudID, "інший"); err != nil {
		t.Fatal(err)
	}
	if b, _ := repo.Busy(context.Background(), link.CloudID); b == nil {
		t.Fatal("чужу позначку прибрано")
	}
}
