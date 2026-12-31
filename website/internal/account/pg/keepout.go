package pg

import (
	"context"

	"gameshed/internal/account"
	"gameshed/internal/db"
)

func (s *Store) KeepOut(ctx context.Context, who []account.Identity) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		for _, w := range who {
			if err := s.exec(ctx, false, `INSERT INTO kept_out_identity (identity_hash, address_hash) VALUES ($1, $2) ON CONFLICT DO NOTHING`, w.Hash[:], w.Address[:]); err != nil {
				return err
			}
		}
		return nil
	})
}

func bytea(hashes [][32]byte) [][]byte {
	out := make([][]byte, len(hashes))
	for i := range hashes {
		out[i] = hashes[i][:]
	}
	return out
}

func (s *Store) KeptOut(ctx context.Context, hashes ...[32]byte) (kept bool, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM kept_out_identity WHERE identity_hash = ANY ($1::bytea[]))`, bytea(hashes)).Scan(&kept)
	return kept, err
}

func (s *Store) LetIn(ctx context.Context, hashes ...[32]byte) error {
	return s.exec(ctx, false, `DELETE FROM kept_out_identity WHERE identity_hash = ANY ($1::bytea[]) OR address_hash = ANY ($1::bytea[])`, bytea(hashes))
}
