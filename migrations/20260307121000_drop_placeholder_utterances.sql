-- +goose Up
DELETE FROM utterances
WHERE btrim(text_clean) = 'Neautorizováno!';

-- +goose Down
SELECT 1;