package auction

import (
	"context"
	"fullcycle-auction_go/internal/entity/auction_entity"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/mongo/integration/mtest"
)

// TestCreateAuction_SchedulesClosureWithoutBlocking proves that creating an
// auction does not block the caller waiting for AUCTION_INTERVAL to elapse:
// the closure routine must run in the background.
func TestCreateAuction_SchedulesClosureWithoutBlocking(t *testing.T) {
	if err := os.Setenv("AUCTION_INTERVAL", "2s"); err != nil {
		t.Fatalf("failed to set AUCTION_INTERVAL: %v", err)
	}
	defer os.Unsetenv("AUCTION_INTERVAL")

	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("CreateAuction returns immediately instead of waiting for the auction to expire", func(mt *mtest.T) {
		repo := &AuctionRepository{
			Collection:      mt.Coll,
			auctionInterval: getAuctionInterval(),
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())

		newAuction, entityErr := auction_entity.CreateAuction(
			"Playstation 5",
			"Electronics",
			"Brand new sealed Playstation 5 console",
			auction_entity.New)
		if entityErr != nil {
			t.Fatalf("failed to build auction entity: %v", entityErr)
		}

		start := time.Now()
		if createErr := repo.CreateAuction(context.Background(), newAuction); createErr != nil {
			t.Fatalf("failed to create auction: %v", createErr)
		}
		elapsed := time.Since(start)

		if elapsed >= repo.auctionInterval {
			t.Fatalf("CreateAuction blocked the caller for %v; expected it to return well before AUCTION_INTERVAL (%v)", elapsed, repo.auctionInterval)
		}

		insertEvent := mt.GetStartedEvent()
		if insertEvent == nil || insertEvent.CommandName != "insert" {
			t.Fatalf("expected an insert command to be issued on creation, got %v", insertEvent)
		}
	})
}

// TestAuctionClosureRoutine_ClosesAuctionOnceItExpires proves the auto-closing
// scenario itself: once an auction's configured duration elapses, its status
// is updated to Completed with no manual intervention. The routine is invoked
// synchronously (as CreateAuction otherwise does in a goroutine) so the test
// has no concurrent access to the mock client's state.
func TestAuctionClosureRoutine_ClosesAuctionOnceItExpires(t *testing.T) {
	mt := mtest.New(t, mtest.NewOptions().ClientType(mtest.Mock))

	mt.Run("the scheduled closure routine marks the auction as Completed", func(mt *mtest.T) {
		repo := &AuctionRepository{
			Collection:      mt.Coll,
			auctionInterval: 200 * time.Millisecond,
		}

		mt.AddMockResponses(mtest.CreateSuccessResponse())

		start := time.Now()
		repo.triggerAuctionClosureRoutine("some-auction-id")
		elapsed := time.Since(start)

		if elapsed < repo.auctionInterval {
			t.Fatalf("expected the closure routine to wait out the auction interval (%v) before closing it, only waited %v", repo.auctionInterval, elapsed)
		}

		updateEvent := mt.GetStartedEvent()
		if updateEvent == nil || updateEvent.CommandName != "update" {
			t.Fatalf("expected the expired auction to be closed with an update command, got %v", updateEvent)
		}
	})
}
