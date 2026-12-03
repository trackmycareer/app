-- Review packets: a curated, snapshotted summary of a user's wins,
-- certifications and skills for a period, shareable with a manager through
-- expiring links. The document column holds the rendered snapshot built from
-- an explicit allow list in internal/packet; it never contains compensation,
-- email, study notes or skill notes.
CREATE TABLE review_packets (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title              VARCHAR(120) NOT NULL,
    period_preset      VARCHAR(20) NOT NULL
        CHECK (period_preset IN ('current_job', 'last_quarter', 'last_6_months', 'custom')),
    period_start       DATE NOT NULL,
    period_end         DATE NOT NULL,
    template           VARCHAR(20) NOT NULL
        CHECK (template IN ('brag_doc', 'by_tag', 'chronological')),
    tag_section_ids    UUID[] NOT NULL DEFAULT '{}',
    intro              TEXT NOT NULL DEFAULT '',
    goals              TEXT NOT NULL DEFAULT '',
    document           JSONB NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    content_updated_at TIMESTAMPTZ,
    CHECK (period_end >= period_start)
);

CREATE INDEX idx_review_packets_user ON review_packets(user_id, updated_at DESC);

-- Curation state: one row per source item the user has seen in the builder,
-- included or not. content is the saved allow-listed copy of the source, so a
-- packet never changes silently when the underlying win is edited.
CREATE TABLE review_packet_items (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    packet_id      UUID NOT NULL REFERENCES review_packets(id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source_type    VARCHAR(20) NOT NULL
        CHECK (source_type IN ('win', 'certification', 'skill')),
    source_id      UUID NOT NULL,
    included       BOOLEAN NOT NULL,
    highlight_rank SMALLINT CHECK (highlight_rank BETWEEN 1 AND 5),
    note           TEXT,
    content        JSONB NOT NULL,
    UNIQUE (packet_id, source_type, source_id)
);

CREATE INDEX idx_review_packet_items_user ON review_packet_items(user_id);
CREATE UNIQUE INDEX idx_review_packet_items_rank
    ON review_packet_items(packet_id, highlight_rank) WHERE highlight_rank IS NOT NULL;

-- Share links. Only a SHA-256 hash of the token is stored; the token itself is
-- returned once, on creation. No reader identity (IP, user agent, user id) is
-- ever recorded, only aggregate open counts.
CREATE TABLE packet_share_links (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    packet_id       UUID NOT NULL REFERENCES review_packets(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label           VARCHAR(60) NOT NULL,
    token_hash      BYTEA NOT NULL UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    first_opened_at TIMESTAMPTZ,
    last_opened_at  TIMESTAMPTZ,
    open_count      INT NOT NULL DEFAULT 0
);

CREATE INDEX idx_packet_share_links_packet ON packet_share_links(packet_id, created_at DESC);
CREATE INDEX idx_packet_share_links_user ON packet_share_links(user_id);
