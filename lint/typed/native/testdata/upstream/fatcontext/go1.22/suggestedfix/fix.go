package suggestedfix

import "context"

func _() {
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		ctx := context.WithValue(ctx, "key", i)
		ctx = context.WithValue(ctx, "other", "val")
	}

	for i := 0; i < 10; i++ {
		ctx = context.WithValue(ctx, "key", i) //@ diag("nested context in loop")
		ctx = context.WithValue(ctx, "other", "val")
	}
}
