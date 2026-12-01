package log

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	logqlerr "github.com/grafana/loki/v3/pkg/logql/errors"
)

func TestLabelsBuilder_Get(t *testing.T) {
	lbs := labels.FromStrings("already", "in")
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))
	b.Reset()
	b.Set(StructuredMetadataLabel, "foo", "bar")
	b.Set(ParsedLabel, "bar", "buzz")

	_, category, ok := b.GetWithCategory("bar")
	require.Equal(t, ParsedLabel, category)
	require.True(t, ok)
	require.False(t, b.referencedStructuredMetadata)

	_, category, ok = b.GetWithCategory("foo")
	require.Equal(t, StructuredMetadataLabel, category)
	require.True(t, ok)
	require.True(t, b.referencedStructuredMetadata)

	b.Del("foo")
	_, _, ok = b.GetWithCategory("foo")
	require.False(t, ok)
	v, category, ok := b.GetWithCategory("bar")
	require.True(t, ok)
	require.Equal(t, "buzz", v)
	require.Equal(t, ParsedLabel, category)
	v, category, ok = b.GetWithCategory("already")
	require.True(t, ok)
	require.Equal(t, "in", v)
	require.Equal(t, StreamLabel, category)
	b.Del("bar")
	_, _, ok = b.GetWithCategory("bar")
	require.False(t, ok)
	b.Del("already")
	_, _, ok = b.GetWithCategory("already")
	require.False(t, ok)
}

func TestLabelsBuilder_BaseHas(t *testing.T) {
	lbs := labels.FromStrings("already", "in")
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))
	b.Reset()
	require.True(t, b.BaseHas("already"))
	require.False(t, b.BaseHas("missing"))

	b.Del("already")
	require.False(t, b.BaseHas("already"))
}

func TestLabelsBuilder_GroupedLabels_ByAfterDelete(t *testing.T) {
	lbs := labels.FromStrings("app", "a", "name", "stream")
	b := NewBaseLabelsBuilderWithGrouping([]string{"name"}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))

	// A deleted stream label is not grouped on.
	b.Reset()
	b.Del("name")
	require.Equal(t, labels.EmptyLabels(), b.GroupedLabels().Labels())

	// A label added after the delete is.
	b.Reset()
	b.Del("name")
	b.Set(ParsedLabel, "name", "parsed")
	require.Equal(t, labels.FromStrings("name", "parsed"), b.GroupedLabels().Labels())
}

func TestLabelsBuilder_LabelsError(t *testing.T) {
	lbs := labels.FromStrings("already", "in")
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))
	b.Reset()
	b.SetErr("err", nil)
	lbsWithErr := b.LabelsResult()

	expectedLbs := labels.FromStrings(
		logqlerr.ErrorLabel, "err",
		"already", "in",
	)
	require.Equal(t, expectedLbs, lbsWithErr.Labels())
	require.Equal(t, expectedLbs.String(), lbsWithErr.String())
	require.Equal(t, labels.StableHash(expectedLbs), lbsWithErr.Hash())
	require.Equal(t, labels.FromStrings("already", "in"), lbsWithErr.Stream())
	require.Equal(t, labels.EmptyLabels(), lbsWithErr.StructuredMetadata())
	require.Equal(t, labels.FromStrings(logqlerr.ErrorLabel, "err"), lbsWithErr.Parsed())

	// make sure the original labels is unchanged.
	require.Equal(t, labels.FromStrings("already", "in"), lbs)
}

func TestLabelsBuilder_LabelsErrorFromAdd(t *testing.T) {
	lbs := labels.FromStrings("already", "in")
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))

	// This works for any category
	b.ResetAndAdd(StructuredMetadataLabel, labels.FromStrings(logqlerr.ErrorLabel, "test error", logqlerr.ErrorDetailsLabel, "test details"))
	lbsWithErr := b.LabelsResult()

	expectedLbs := labels.FromStrings(
		logqlerr.ErrorLabel, "test error",
		logqlerr.ErrorDetailsLabel, "test details",
		"already", "in",
	)
	require.Equal(t, expectedLbs, lbsWithErr.Labels())
	require.Equal(t, expectedLbs.String(), lbsWithErr.String())
	require.Equal(t, labels.StableHash(expectedLbs), lbsWithErr.Hash())
	require.Equal(t, labels.FromStrings("already", "in"), lbsWithErr.Stream())
	require.Equal(t, labels.EmptyLabels(), lbsWithErr.StructuredMetadata())
	require.Equal(t, labels.FromStrings(logqlerr.ErrorLabel, "test error", logqlerr.ErrorDetailsLabel, "test details"), lbsWithErr.Parsed())

	// make sure the original labels is unchanged.
	require.Equal(t, labels.FromStrings("already", "in"), lbs)
}

func TestLabelsBuilder_IntoMap(t *testing.T) {
	strs := []string{
		"namespace", "loki",
		"job", "us-central1/loki",
		"cluster", "us-central1",
		"ToReplace", "text",
	}
	lbs := labels.FromStrings(strs...)

	t.Run("it still copies the map after a Reset", func(t *testing.T) {
		b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))

		m := map[string]string{}
		b.IntoMap(m)

		require.Equal(t, map[string]string{
			"namespace": "loki",
			"job":       "us-central1/loki",
			"cluster":   "us-central1",
			"ToReplace": "text",
		}, m)

		b.Reset()

		m2 := map[string]string{}
		b.IntoMap(m2)
		require.Equal(t, map[string]string{
			"namespace": "loki",
			"job":       "us-central1/loki",
			"cluster":   "us-central1",
			"ToReplace": "text",
		}, m2)
	})

	t.Run("it can copy the map several times", func(t *testing.T) {
		b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))

		m := map[string]string{}
		b.IntoMap(m)

		require.Equal(t, map[string]string{
			"namespace": "loki",
			"job":       "us-central1/loki",
			"cluster":   "us-central1",
			"ToReplace": "text",
		}, m)

		m2 := map[string]string{}
		b.IntoMap(m2)
		require.Equal(t, map[string]string{
			"namespace": "loki",
			"job":       "us-central1/loki",
			"cluster":   "us-central1",
			"ToReplace": "text",
		}, m2)
	})
}

func TestLabelsBuilder_LabelsResult(t *testing.T) {
	strs := []string{
		"namespace", "loki",
		"job", "us-central1/loki",
		"cluster", "us-central1",
		"ToReplace", "text",
	}
	lbs := labels.FromStrings(strs...)
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))
	b.Reset()
	assertLabelResult(t, lbs, b.LabelsResult())
	b.SetErr("err", nil)
	withErr := labels.FromStrings(append(strs, logqlerr.ErrorLabel, "err")...)
	assertLabelResult(t, withErr, b.LabelsResult())

	b.Set(StructuredMetadataLabel, "foo", "bar")
	b.Set(StreamLabel, "namespace", "tempo")
	b.Set(ParsedLabel, "buzz", "fuzz")
	b.Set(ParsedLabel, "ToReplace", "other")
	b.Del("job")

	expectedStreamLbls := labels.FromStrings(
		"namespace", "tempo",
		"cluster", "us-central1",
	)
	expectedStucturedMetadataLbls := labels.FromStrings(
		"foo", "bar",
	)
	expectedParsedLbls := labels.FromStrings(
		logqlerr.ErrorLabel, "err",
		"buzz", "fuzz",
		"ToReplace", "other",
	)

	expected := mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	assertLabelResult(t, expected, b.LabelsResult())
	// cached.
	assertLabelResult(t, expected, b.LabelsResult())

	actual := b.LabelsResult()
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())

	b.Reset()
	b.Set(StreamLabel, "namespace", "tempo")
	b.Set(StreamLabel, "bazz", "tazz")
	b.Set(StructuredMetadataLabel, "bazz", "sazz")
	b.Set(ParsedLabel, "ToReplace", "other")

	expectedStreamLbls = labels.FromStrings(
		"namespace", "tempo",
		"cluster", "us-central1",
		"job", "us-central1/loki",
	)
	expectedStucturedMetadataLbls = labels.FromStrings(
		"bazz", "sazz",
	)
	expectedParsedLbls = labels.FromStrings(
		"ToReplace", "other",
	)

	expected = mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)
	assertLabelResult(t, expected, b.LabelsResult())
	// cached.
	assertLabelResult(t, expected, b.LabelsResult())
	actual = b.LabelsResult()
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())
}

func TestLabelsBuilder_Set(t *testing.T) {
	strs := []string{
		"namespace", "loki",
		"cluster", "us-central1",
		"toreplace", "fuzz",
	}
	lbs := labels.FromStrings(strs...)
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))

	// test duplicating stream label with parsed label
	b.Set(StructuredMetadataLabel, "stzz", "stvzz")
	b.Set(ParsedLabel, "toreplace", "buzz")
	expectedStreamLbls := labels.FromStrings("namespace", "loki", "cluster", "us-central1")
	expectedStucturedMetadataLbls := labels.FromStrings("stzz", "stvzz")
	expectedParsedLbls := labels.FromStrings("toreplace", "buzz")

	expected := mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	actual := b.LabelsResult()
	assertLabelResult(t, expected, actual)
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())

	b.Reset()

	// test duplicating structured metadata label with parsed label
	b.Set(StructuredMetadataLabel, "stzz", "stvzz")
	b.Set(StructuredMetadataLabel, "toreplace", "muzz")
	b.Set(ParsedLabel, "toreplace", "buzz")
	expectedStreamLbls = labels.FromStrings("namespace", "loki", "cluster", "us-central1")
	expectedStucturedMetadataLbls = labels.FromStrings("stzz", "stvzz")
	expectedParsedLbls = labels.FromStrings("toreplace", "buzz")

	expected = mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	actual = b.LabelsResult()
	assertLabelResult(t, expected, actual)
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())

	b.Reset()

	// test duplicating stream label with structured meta data label
	b.Set(StructuredMetadataLabel, "toreplace", "muzz")
	b.Set(ParsedLabel, "stzz", "stvzz")
	expectedStreamLbls = labels.FromStrings("namespace", "loki", "cluster", "us-central1")
	expectedStucturedMetadataLbls = labels.FromStrings("toreplace", "muzz")
	expectedParsedLbls = labels.FromStrings("stzz", "stvzz")

	expected = mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	actual = b.LabelsResult()
	assertLabelResult(t, expected, actual)
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())

	b.Reset()

	// test duplicating parsed label with structured meta data label
	b.Set(ParsedLabel, "toreplace", "puzz")
	b.Set(StructuredMetadataLabel, "stzz", "stvzzz")
	b.Set(StructuredMetadataLabel, "toreplace", "muzz")
	expectedStreamLbls = labels.FromStrings("namespace", "loki", "cluster", "us-central1")
	expectedStucturedMetadataLbls = labels.FromStrings("stzz", "stvzzz")
	expectedParsedLbls = labels.FromStrings("toreplace", "puzz")

	expected = mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	actual = b.LabelsResult()
	assertLabelResult(t, expected, actual)
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())

	b.Reset()

	// test duplicating structured meta data label with stream label
	b.Set(ParsedLabel, "stzz", "stvzzz")
	b.Set(StructuredMetadataLabel, "toreplace", "muzz")
	expectedStreamLbls = labels.FromStrings("namespace", "loki", "cluster", "us-central1")
	expectedStucturedMetadataLbls = labels.FromStrings("toreplace", "muzz")
	expectedParsedLbls = labels.FromStrings("stzz", "stvzzz")

	expected = mergeLabels(expectedStreamLbls, expectedStucturedMetadataLbls, expectedParsedLbls)

	actual = b.LabelsResult()
	assertLabelResult(t, expected, actual)
	assert.Equal(t, expectedStreamLbls, actual.Stream())
	assert.Equal(t, expectedStucturedMetadataLbls, actual.StructuredMetadata())
	assert.Equal(t, expectedParsedLbls, actual.Parsed())
}

func TestLabelsBuilder_UnsortedLabels(t *testing.T) {
	strs := []string{
		"namespace", "loki",
		"cluster", "us-central1",
		"toreplace", "fuzz",
	}
	lbs := labels.FromStrings(strs...)
	b := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))
	b.add[StructuredMetadataLabel] = []labels.Label{{Name: "toreplace", Value: "buzz"}, {Name: "fzz", Value: "bzz"}}
	b.add[ParsedLabel] = []labels.Label{{Name: "pzz", Value: "pvzz"}}
	expected := []labels.Label{{Name: "cluster", Value: "us-central1"}, {Name: "namespace", Value: "loki"}, {Name: "fzz", Value: "bzz"}, {Name: "toreplace", Value: "buzz"}, {Name: "pzz", Value: "pvzz"}}
	actual := b.UnsortedLabels(nil)
	require.ElementsMatch(t, expected, actual)

	b.Reset()
	b.add[StructuredMetadataLabel] = []labels.Label{{Name: "fzz", Value: "bzz"}}
	b.add[ParsedLabel] = []labels.Label{{Name: "toreplace", Value: "buzz"}, {Name: "pzz", Value: "pvzz"}}
	expected = []labels.Label{{Name: "cluster", Value: "us-central1"}, {Name: "namespace", Value: "loki"}, {Name: "fzz", Value: "bzz"}, {Name: "toreplace", Value: "buzz"}, {Name: "pzz", Value: "pvzz"}}
	actual = b.UnsortedLabels(nil)
	sortLabelSlice(expected)
	sortLabelSlice(actual)
	assert.Equal(t, expected, actual)

	b.Reset()
	b.add[StructuredMetadataLabel] = []labels.Label{{Name: "fzz", Value: "bzz"}, {Name: "toreplacezz", Value: "test"}}
	b.add[ParsedLabel] = []labels.Label{{Name: "toreplacezz", Value: "buzz"}, {Name: "pzz", Value: "pvzz"}}
	expected = []labels.Label{{Name: "cluster", Value: "us-central1"}, {Name: "namespace", Value: "loki"}, {Name: "fzz", Value: "bzz"}, {Name: "toreplace", Value: "fuzz"}, {Name: "pzz", Value: "pvzz"}, {Name: "toreplacezz", Value: "buzz"}}
	actual = b.UnsortedLabels(nil)
	sortLabelSlice(expected)
	sortLabelSlice(actual)
	assert.Equal(t, expected, actual)
}

func sortLabelSlice(l []labels.Label) {
	slices.SortFunc(l, func(a, b labels.Label) int {
		return strings.Compare(a.Name, b.Name)
	})
}

// A future vendor
// bump that changes StableHash's internal separator byte would only be
// caught here, not by the compiler - see the comment on hashSep in
// labels_stringlabels.go.
func TestHashSorted_MatchesStableHash(t *testing.T) {
	h := newHasher()

	cases := map[string][]labels.Label{
		"empty": {},
		"single": {
			{Name: "level", Value: "info"},
		},
		"typical": {
			{Name: "namespace", Value: "loki"},
			{Name: "job", Value: "us-central1/loki"},
			{Name: "cluster", Value: "us-central1"},
			{Name: "level", Value: "info"},
		},
		"empty values": {
			{Name: "foo", Value: ""},
			{Name: "bar", Value: ""},
		},
		"non-ascii": {
			{Name: "msg", Value: "héllo wörld"},
			{Name: "lang", Value: "日本語"},
		},
	}

	// Exercise the xxhash.New()/Write-API fallback both HashSorted and
	// StableHash switch to once the buffer would exceed 1KB.
	big := make([]labels.Label, 50)
	for i := range big {
		big[i] = labels.Label{Name: fmt.Sprintf("label_%02d", i), Value: strings.Repeat("v", 30)}
	}
	cases["1KB+ fallback"] = big

	for name, buf := range cases {
		t.Run(name, func(t *testing.T) {
			sortLabelSlice(buf)
			want := labels.StableHash(labels.New(buf...))
			got := h.HashSorted(buf)
			require.Equal(t, want, got)
		})
	}
}

func TestLabelsBuilder_GroupedLabelsResult(t *testing.T) {
	strs := []string{
		"namespace", "loki",
		"job", "us-central1/loki",
		"cluster", "us-central1",
	}
	lbs := labels.FromStrings(strs...)
	b := NewBaseLabelsBuilderWithGrouping([]string{"namespace"}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
	b.Reset()
	assertLabelResult(t, labels.FromStrings("namespace", "loki"), b.GroupedLabels())
	b.SetErr("err", nil)
	assertLabelResult(t, labels.FromStrings("namespace", "loki", logqlerr.ErrorLabel, "err"), b.GroupedLabels())

	b.Reset()
	b.Set(StructuredMetadataLabel, "foo", "bar")
	b.Set(StreamLabel, "namespace", "tempo")
	b.Set(ParsedLabel, "buzz", "fuzz")
	b.Del("job")
	expected := labels.FromStrings("namespace", "tempo")
	assertLabelResult(t, expected, b.GroupedLabels())
	// cached.
	assertLabelResult(t, expected, b.GroupedLabels())

	b = NewBaseLabelsBuilderWithGrouping([]string{"job"}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
	assertLabelResult(t, labels.FromStrings("job", "us-central1/loki"), b.GroupedLabels())
	assertLabelResult(t, labels.FromStrings("job", "us-central1/loki"), b.GroupedLabels())
	b.Del("job")
	assertLabelResult(t, labels.EmptyLabels(), b.GroupedLabels())
	b.Reset()
	b.Set(StreamLabel, "namespace", "tempo")
	assertLabelResult(t, labels.FromStrings("job", "us-central1/loki"), b.GroupedLabels())
	require.False(t, b.referencedStructuredMetadata)

	b = NewBaseLabelsBuilderWithGrouping([]string{"foo"}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
	b.Set(StructuredMetadataLabel, "foo", "bar")
	assertLabelResult(t, labels.FromStrings("foo", "bar"), b.GroupedLabels())
	require.True(t, b.referencedStructuredMetadata)

	b = NewBaseLabelsBuilderWithGrouping([]string{"job"}, nil, true, false).ForLabels(lbs, labels.StableHash(lbs))
	b.Del("job")
	b.Set(StructuredMetadataLabel, "foo", "bar")
	b.Set(StreamLabel, "job", "something")
	expected = labels.FromStrings(
		"namespace", "loki",
		"cluster", "us-central1",
		"foo", "bar",
	)
	assertLabelResult(t, expected, b.GroupedLabels())
	require.False(t, b.referencedStructuredMetadata)

	b = NewBaseLabelsBuilderWithGrouping([]string{"foo"}, nil, true, false).ForLabels(lbs, labels.StableHash(lbs))
	b.Set(StructuredMetadataLabel, "foo", "bar")
	expected = labels.FromStrings(
		"namespace", "loki",
		"job", "us-central1/loki",
		"cluster", "us-central1",
	)
	assertLabelResult(t, expected, b.GroupedLabels())
	require.True(t, b.referencedStructuredMetadata)

	b = NewBaseLabelsBuilderWithGrouping(nil, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
	b.Set(StructuredMetadataLabel, "foo", "bar")
	b.Set(StreamLabel, "job", "something")
	expected = labels.FromStrings(
		"namespace", "loki",
		"job", "something",
		"cluster", "us-central1",
		"foo", "bar",
	)
	assertLabelResult(t, expected, b.GroupedLabels())
}

func TestLabelsBuilder_GroupedLabelsResult_PipelineError(t *testing.T) {
	lbs := labels.FromStrings("namespace", "loki", "pod", "p1")

	t.Run("details set without an error keep the grouped labels and report no error label", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping([]string{"pod"}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.SetErrorDetails("Malformed JSON error")

		assertLabelResult(t, labels.FromStrings("pod", "p1"), b.GroupedLabels())
	})

	t.Run("noLabels reports the error instead of an empty result", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping(nil, nil, false, true).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.SetErr("JSONParserErr", errors.New("Malformed JSON error"))

		assertLabelResult(t, labels.FromStrings(
			logqlerr.ErrorLabel, "JSONParserErr",
			logqlerr.ErrorDetailsLabel, "Malformed JSON error",
		), b.GroupedLabels())
	})

	t.Run("without() reports each error label once", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping([]string{"pod"}, nil, true, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.SetErr("JSONParserErr", nil)

		assertLabelResult(t, labels.FromStrings(
			"namespace", "loki",
			logqlerr.ErrorLabel, "JSONParserErr",
		), b.GroupedLabels())
	})

	t.Run("the builder's details replace a parsed __error_details__", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping([]string{"pod"}, nil, true, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.Set(ParsedLabel, logqlerr.ErrorDetailsLabel, "from the line")
		b.SetErr("SampleExtractionErr", errors.New("bad number"))

		assertLabelResult(t, labels.FromStrings(
			"namespace", "loki",
			logqlerr.ErrorLabel, "SampleExtractionErr",
			logqlerr.ErrorDetailsLabel, "bad number",
		), b.GroupedLabels())
	})

	t.Run("an error with no details drops a parsed __error_details__", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping([]string{"pod"}, nil, true, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.Set(ParsedLabel, logqlerr.ErrorDetailsLabel, "from the line")
		b.SetErr("SampleExtractionErr", nil)

		assertLabelResult(t, labels.FromStrings(
			"namespace", "loki",
			logqlerr.ErrorLabel, "SampleExtractionErr",
		), b.GroupedLabels())
	})

	t.Run("grouping by __error__ reports the builder's value once", func(t *testing.T) {
		b := NewBaseLabelsBuilderWithGrouping([]string{logqlerr.ErrorLabel}, nil, false, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		b.SetErr("JSONParserErr", nil)

		assertLabelResult(t, labels.FromStrings(logqlerr.ErrorLabel, "JSONParserErr"), b.GroupedLabels())
	})

	t.Run("the builder's error replaces a stream label named __error__", func(t *testing.T) {
		base := labels.FromStrings(logqlerr.ErrorLabel, "frombase", "pod", "p1")
		b := NewBaseLabelsBuilderWithGrouping([]string{logqlerr.ErrorLabel}, nil, false, false).ForLabels(base, labels.StableHash(base))
		b.Reset()
		b.SetErr("JSONParserErr", nil)

		assertLabelResult(t, labels.FromStrings(logqlerr.ErrorLabel, "JSONParserErr"), b.GroupedLabels())
	})
}

func TestLabelsBuilder_SetErr(t *testing.T) {
	lbs := labels.FromStrings("pod", "p1")

	newBuilder := func(hints ParserHint) *LabelsBuilder {
		b := NewBaseLabelsBuilderWithGrouping(nil, hints, false, false).ForLabels(lbs, labels.StableHash(lbs))
		b.Reset()
		return b
	}

	t.Run("sets the error and its details together", func(t *testing.T) {
		b := newBuilder(nil)
		b.SetErr("JSONParserErr", errors.New("Malformed JSON error"))

		require.Equal(t, "JSONParserErr", b.GetErr())
		require.Equal(t, "Malformed JSON error", b.GetErrorDetails())
	})

	t.Run("leaves no details when passed a nil error", func(t *testing.T) {
		b := newBuilder(nil)
		b.SetErr("JSONParserErr", nil)

		require.False(t, b.HasErrorDetails())
	})

	t.Run("a replacing error drops the details of the one before it", func(t *testing.T) {
		b := newBuilder(nil)
		b.SetErr("JSONParserErr", errors.New("Malformed JSON error"))
		b.SetErr("SampleExtractionErr", nil)

		require.Equal(t, "SampleExtractionErr", b.GetErr())
		require.False(t, b.HasErrorDetails())
	})
}

// TestLabelsBuilder_PreserveErrorIsAnOrdinaryLabel checks that __preserve_error__ has no special
// meaning to the builder. A line that carries it, from any category, keeps it unchanged even
// when the line errors.
func TestLabelsBuilder_PreserveErrorIsAnOrdinaryLabel(t *testing.T) {
	const preserveErrorLabel = "__preserve_error__"

	buildErrored := func(category LabelCategory, groups []string, without bool) *LabelsBuilder {
		base := labels.FromStrings("pod", "p1")
		if category == StreamLabel {
			base = labels.FromStrings("pod", "p1", preserveErrorLabel, "true")
		}
		b := NewBaseLabelsBuilderWithGrouping(groups, nil, without, false).ForLabels(base, labels.StableHash(base))
		b.Reset()
		if category != StreamLabel {
			b.Set(category, preserveErrorLabel, "true")
		}
		b.SetErr("SampleExtractionErr", nil)
		return b
	}

	t.Run("survives an errored line with no grouping, whichever category it came from", func(t *testing.T) {
		for _, category := range []LabelCategory{StreamLabel, StructuredMetadataLabel, ParsedLabel} {
			b := buildErrored(category, nil, false)
			require.Equal(t, "true", b.LabelsResult().Labels().Get(preserveErrorLabel), "category %v", category)
		}
	})

	t.Run("without(pod) keeps it, whichever category it came from", func(t *testing.T) {
		for _, category := range []LabelCategory{StreamLabel, StructuredMetadataLabel, ParsedLabel} {
			b := buildErrored(category, []string{"pod"}, true)
			require.Equal(t, "true", b.GroupedLabels().Labels().Get(preserveErrorLabel), "category %v", category)
		}
	})

	t.Run("by(pod) drops it like any other label the grouping does not name, whichever category it came from", func(t *testing.T) {
		for _, category := range []LabelCategory{StreamLabel, StructuredMetadataLabel, ParsedLabel} {
			b := buildErrored(category, []string{"pod"}, false)
			require.False(t, b.GroupedLabels().Labels().Has(preserveErrorLabel), "category %v", category)
		}
	})
}

func TestParserFieldCache(t *testing.T) {
	t.Run("lookup resolves a key once while the cache has room", func(t *testing.T) {
		cache := parserFieldCache{}
		calls := 0
		resolve := func() (string, bool) {
			calls++
			return "name", true
		}

		for range 2 {
			labelName, extract := cache.lookup([]byte("key"), resolve)
			require.Equal(t, "name", labelName)
			require.True(t, extract)
		}
		require.Equal(t, 1, calls)
	})

	t.Run("lookup stores at most MaxParserFieldCacheSize keys and resolves the other keys on every call", func(t *testing.T) {
		cache := parserFieldCache{}
		calls := 0
		resolve := func() (string, bool) {
			calls++
			return "name", true
		}
		for i := range MaxParserFieldCacheSize {
			cache.lookup(fmt.Appendf(nil, "key%d", i), resolve)
		}
		require.Len(t, cache, MaxParserFieldCacheSize)

		calls = 0
		cache.lookup([]byte("key0"), resolve)
		require.Equal(t, 0, calls)

		for range 2 {
			cache.lookup([]byte("late"), resolve)
		}
		require.Equal(t, 2, calls)
		require.Len(t, cache, MaxParserFieldCacheSize)
	})

	t.Run("get keeps the first answer when a later call passes other hints", func(t *testing.T) {
		cache := parserFieldCache{}
		sanitize := func() (string, bool) { return "other", true }
		rejecting := NewParserHint(nil, []string{"wanted"}, false, false, "")

		_, extract := cache.get([]byte("other"), rejecting, sanitize)
		require.False(t, extract)

		_, extract = cache.get([]byte("other"), NoParserHints(), sanitize)
		require.False(t, extract)
	})

	t.Run("get extracts a key when the hints require only its name with the duplicate suffix", func(t *testing.T) {
		cache := parserFieldCache{}
		hints := NewParserHint(nil, []string{"foo_extracted_extracted"}, false, false, "")

		labelName, extract := cache.get([]byte("foo"), hints, func() (string, bool) { return "foo", true })
		require.Equal(t, "foo", labelName)
		require.True(t, extract)

		_, extract = cache.get([]byte("bar"), hints, func() (string, bool) { return "bar", true })
		require.False(t, extract)
	})
}

func assertLabelResult(t *testing.T, lbs labels.Labels, res LabelsResult) {
	t.Helper()
	require.Equal(
		t,
		lbs,
		res.Labels(),
	)
	require.Equal(
		t,
		labels.StableHash(lbs),
		res.Hash(),
	)
	require.Equal(
		t,
		lbs.String(),
		res.String(),
	)
}

func mergeLabels(streamLabels, structuredMetadataLabels, parsedLabels labels.Labels) labels.Labels {
	builder := labels.NewBuilder(streamLabels)

	structuredMetadataLabels.Range(func(l labels.Label) {
		builder.Set(l.Name, l.Value)
	})

	parsedLabels.Range(func(l labels.Label) {
		builder.Set(l.Name, l.Value)
	})

	return builder.Labels()
}

// benchmark streamLineSampleExtractor.Process method
func BenchmarkStreamLineSampleExtractor_Process(b *testing.B) {
	// Setup some test data
	baseLabels := labels.FromStrings(
		"namespace", "prod",
		"cluster", "us-east-1",
		"pod", "my-pod-123",
		"container", "main",
		"stream", "stdout",
	)

	structuredMeta := labels.FromStrings(
		"level", "info",
		"caller", "http.go:42",
		"user", "john",
		"trace_id", "abc123",
	)

	testLine := []byte(`{"timestamp":"2024-01-01T00:00:00Z","level":"info","message":"test message","duration_ms":150}`)

	// JSON parsing + filtering + label extraction
	matcher := labels.MustNewMatcher(labels.MatchEqual, "level", "info")
	filter := NewStringLabelFilter(matcher)
	stages := []Stage{
		NewJSONParser(false),
		filter,
	}
	ex, err := NewLineSampleExtractor(CountExtractor, stages, []string{}, false, false)
	require.NoError(b, err)
	streamEx := ex.ForStream(baseLabels)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_, _ = streamEx.Process(time.Now().UnixNano(), UnsafeBytes{UnsafeData: testLine}, structuredMeta)
	}
}

func BenchmarkLabelsBuilder_LabelsResult_CacheHit(b *testing.B) {
	for _, n := range []int{1, 4, 16} {
		b.Run(fmt.Sprintf("parsedLabels=%d", n), func(b *testing.B) {
			base := labels.FromStrings("app", "bench", "namespace", "loki")
			builder := NewBaseLabelsBuilder().ForLabels(base, labels.StableHash(base))

			builder.Reset()
			for j := 0; j < n; j++ {
				builder.Set(ParsedLabel, fmt.Sprintf("key_%d", j), "info")
			}
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = builder.LabelsResult()
			}
		})
	}
}

func BenchmarkLabelsBuilder_Add(b *testing.B) {
	sizes := []int{10, 100, 1000, 10000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("size_%d", size), func(b *testing.B) {
			// Pre-generate labels that should be added
			newB := labels.NewScratchBuilder(size)
			for i := 0; i < size; i++ {
				newB.Add(fmt.Sprintf("label_%d", i), fmt.Sprintf("value_%d", i))
			}
			newLabels := newB.Labels()

			lbs := labels.FromStrings("already", "in")
			builder := NewBaseLabelsBuilder().ForLabels(lbs, labels.StableHash(lbs))

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				builder.ResetAndAdd(StructuredMetadataLabel, newLabels)
			}
		})
	}
}

func TestBaseLabelsBuilder_ForLabels_HashCollisionKeepsResultsDistinct(t *testing.T) {
	a, b := collidingLabelPair(t)
	bb := NewBaseLabelsBuilder()

	ra := bb.ForLabels(a, bb.Hash(a)).currentResult
	rb := bb.ForLabels(b, bb.Hash(b)).currentResult
	require.True(t, labels.Equal(a, ra.Stream()))
	require.True(t, labels.Equal(b, rb.Stream()))
}

// collidingLabelPair returns two distinct label sets that collide on labels.StableHash.
func collidingLabelPair(t *testing.T) (labels.Labels, labels.Labels) {
	t.Helper()
	a := labels.FromStrings("cluster", "prod", "namespace", "team", "pod", "39ae2fcfd732c147")
	b := labels.FromStrings("cluster", "prod", "namespace", "team", "pod", "f35246e8ca75a99b")
	require.NotEqual(t, a.String(), b.String())
	require.Equal(t, labels.StableHash(a), labels.StableHash(b), "collision fixture no longer collides on StableHash")
	return a, b
}

// referenceResetAndAdd is the straightforward implementation that ResetAndAdd optimises: reset, then
// add each label in turn, checking for clashes with the base labels and with those added so far.
func referenceResetAndAdd(b *LabelsBuilder, category LabelCategory, lbs labels.Labels) {
	b.Reset()
	lbs.Range(func(l labels.Label) {
		name := l.Name
		if b.BaseHas(name) {
			name += DuplicateSuffix
			if _, _, ok := b.getWithCategory(name); ok {
				return
			}
		}
		if name == logqlerr.ErrorLabel {
			b.err = l.Value
			return
		}
		if name == logqlerr.ErrorDetailsLabel {
			b.errDetails = l.Value
			return
		}
		b.Set(category, name, l.Value)
	})
}

// resetAndAddVariants are the equivalent ways of starting a line from structured metadata.
// Each must leave the builder in an identical state.
var resetAndAddVariants = []struct {
	name string
	fn   func(b *LabelsBuilder, category LabelCategory, lbs labels.Labels)
}{
	{"reference", func(b *LabelsBuilder, category LabelCategory, lbs labels.Labels) {
		b.Reset()
		referenceResetAndAdd(b, category, lbs)
	}},
	{"ResetAndAdd", func(b *LabelsBuilder, category LabelCategory, lbs labels.Labels) {
		b.ResetAndAdd(category, lbs)
	}},
}

func TestLabelsBuilder_ResetAndAdd(t *testing.T) {
	for _, tc := range []struct {
		name     string
		base     labels.Labels
		category LabelCategory
		add      labels.Labels
	}{
		{name: "nothing to add", base: labels.FromStrings("a", "1"), category: StructuredMetadataLabel, add: labels.EmptyLabels()},
		{name: "empty base", base: labels.EmptyLabels(), category: StructuredMetadataLabel, add: labels.FromStrings("a", "1", "b", "2")},
		{name: "disjoint", base: labels.FromStrings("b", "1", "d", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "c", "2", "e", "2")},
		{name: "add all before base", base: labels.FromStrings("x", "1", "y", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "b", "2")},
		{name: "add all after base", base: labels.FromStrings("a", "1", "b", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("x", "2", "y", "2")},
		{name: "duplicate of base gets suffix", base: labels.FromStrings("a", "1", "b", "1", "c", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "b", "2", "d", "2")},
		{name: "duplicate last", base: labels.FromStrings("a", "1", "z", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("b", "2", "z", "2")},
		{name: "all duplicates", base: labels.FromStrings("a", "1", "b", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "b", "2")},
		{name: "suffixed name is a base label", base: labels.FromStrings("a", "1", "a"+DuplicateSuffix, "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "b", "2")},
		{name: "suffixed name is also added", base: labels.FromStrings("a", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a", "2", "a"+DuplicateSuffix, "3")},
		{name: "suffixed name is added first and base label is not duplicated", base: labels.FromStrings("a", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("a"+DuplicateSuffix, "3", "b", "2")},
		{name: "error labels", base: labels.FromStrings("a", "1", "z", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("b", "2", logqlerr.ErrorLabel, "boom", logqlerr.ErrorDetailsLabel, "details", "c", "2")},
		{name: "error labels in base", base: labels.FromStrings(logqlerr.ErrorLabel, "base", "a", "1"), category: StructuredMetadataLabel, add: labels.FromStrings(logqlerr.ErrorLabel, "boom", "b", "2")},
		{name: "duplicate name keeps last value", base: labels.FromStrings("a", "1"), category: StructuredMetadataLabel, add: labels.New(labels.Label{Name: "b", Value: "1"}, labels.Label{Name: "b", Value: "2"}, labels.Label{Name: "c", Value: "1"})},
		{name: "duplicate of base name", base: labels.FromStrings("a", "1"), category: StructuredMetadataLabel, add: labels.New(labels.Label{Name: "a", Value: "1"}, labels.Label{Name: "a", Value: "2"})},
		{name: "duplicate parsed", base: labels.FromStrings("a", "1"), category: ParsedLabel, add: labels.New(labels.Label{Name: "b", Value: "1"}, labels.Label{Name: "b", Value: "2"})},
		{name: "parsed category", base: labels.FromStrings("a", "1"), category: ParsedLabel, add: labels.FromStrings("a", "2", "b", "2")},
		{name: "stream category", base: labels.FromStrings("a", "1"), category: StreamLabel, add: labels.FromStrings("a", "2", "b", "2")},
		{name: "unicode and long names", base: labels.FromStrings("é", "1", "name_with_a_long_prefix_1", "1"), category: StructuredMetadataLabel, add: labels.FromStrings("name_with_a_long_prefix_1", "2", "name_with_a_long_prefix_2", "2", "é", "2")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var results []LabelsResult
			for _, v := range resetAndAddVariants {
				b := NewBaseLabelsBuilder().ForLabels(tc.base, labels.StableHash(tc.base))
				// leave junk behind to be reset
				b.Set(ParsedLabel, "junk", "junk")
				b.Del("a")
				b.SetErr("junk", errors.New("junk"))

				v.fn(b, tc.category, tc.add)
				results = append(results, b.LabelsResult())
				require.Equal(t, results[0].Labels(), results[len(results)-1].Labels(), v.name)
				require.Equal(t, results[0].Stream(), results[len(results)-1].Stream(), v.name)
				require.Equal(t, results[0].StructuredMetadata(), results[len(results)-1].StructuredMetadata(), v.name)
				require.Equal(t, results[0].Parsed(), results[len(results)-1].Parsed(), v.name)
				require.Equal(t, results[0].Hash(), results[len(results)-1].Hash(), v.name)
			}
		})
	}
}

// TestLabelsBuilder_ResetAndAdd_Expected pins down the output of the baseline behaviour.
func TestLabelsBuilder_ResetAndAdd_Expected(t *testing.T) {
	base := labels.FromStrings("a", "1", "c", "1", "e", "1")
	add := labels.FromStrings("a", "2", "b", "2", "c", "2", "d", "2", logqlerr.ErrorLabel, "boom")
	for _, v := range resetAndAddVariants {
		t.Run(v.name, func(t *testing.T) {
			b := NewBaseLabelsBuilder().ForLabels(base, labels.StableHash(base))
			b.Set(ParsedLabel, "junk", "junk")
			v.fn(b, StructuredMetadataLabel, add)

			require.Equal(t, "boom", b.GetErr())
			require.Equal(t, labels.FromStrings(
				logqlerr.ErrorLabel, "boom",
				"a", "1", "a"+DuplicateSuffix, "2",
				"b", "2",
				"c", "1", "c"+DuplicateSuffix, "2",
				"d", "2",
				"e", "1",
			), b.LabelsResult().Labels())
			require.Equal(t, labels.FromStrings("a"+DuplicateSuffix, "2", "b", "2", "c"+DuplicateSuffix, "2", "d", "2"), b.LabelsResult().StructuredMetadata())
			_, ok := b.Get("junk")
			require.False(t, ok)
		})
	}
}

// BenchmarkStreamLineSampleExtractor_Process_StructuredMetadata measures a realistic
// metric query on a stream with many stream labels and structured metadata labels,
// where the work of starting each line from the structured metadata dominates.
func BenchmarkStreamLineSampleExtractor_ProcessStructuredMetadata(b *testing.B) {
	for _, tc := range []struct{ stream, metadata int }{{5, 4}, {10, 10}, {15, 30}, {30, 100}} {
		b.Run(fmt.Sprintf("stream=%d/metadata=%d", tc.stream, tc.metadata), func(b *testing.B) {
			// Interleave names so that the sorted order of the two sets is mixed, and make
			// every tenth structured metadata name collide with a stream label.
			sb := labels.NewScratchBuilder(tc.stream)
			for i := 0; i < tc.stream; i++ {
				sb.Add(fmt.Sprintf("label_%03d", i*3), fmt.Sprintf("stream-value-%d", i))
			}
			sb.Sort()
			baseLabels := sb.Labels()

			mb := labels.NewScratchBuilder(tc.metadata)
			for i := 0; i < tc.metadata; i++ {
				n := i*3 + 1
				if i%10 == 9 {
					n = (i / 10 % tc.stream) * 3 // duplicate of a stream label
				}
				mb.Add(fmt.Sprintf("label_%03d", n), fmt.Sprintf("metadata-value-%d", i))
			}
			mb.Sort()
			structuredMeta := mb.Labels()

			line := UnsafeBytes{UnsafeData: []byte(`{"timestamp":"2024-01-01T00:00:00Z","level":"info","message":"test message","duration_ms":150}`)}
			ex, err := NewLineSampleExtractor(CountExtractor, []Stage{NewJSONParser(false)}, []string{"level"}, false, false)
			require.NoError(b, err)
			streamEx := ex.ForStream(baseLabels)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = streamEx.Process(1, line, structuredMeta)
			}
		})
	}
}

func TestLabelsBuilder_ResetAndAdd_Random(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	names := []string{"a", "a" + DuplicateSuffix, "b", "c", "c" + DuplicateSuffix, "d", "e", logqlerr.ErrorLabel, logqlerr.ErrorDetailsLabel, logqlerr.ErrorLabel + DuplicateSuffix}
	pick := func(maxRepeat int) labels.Labels {
		var ls []labels.Label
		for _, n := range names {
			for range rnd.Intn(maxRepeat + 1) {
				ls = append(ls, labels.Label{Name: n, Value: fmt.Sprint(rnd.Intn(100))})
			}
		}
		return labels.New(ls...)
	}
	for i := 0; i < 2000; i++ {
		base, add := pick(1), pick(2) // only the added labels may repeat a name
		category := LabelCategory(rnd.Intn(numValidCategories))
		a := NewBaseLabelsBuilder().ForLabels(base, labels.StableHash(base))
		b := NewBaseLabelsBuilder().ForLabels(base, labels.StableHash(base))
		referenceResetAndAdd(a, category, add)
		b.ResetAndAdd(category, add)
		require.Equal(t, a.add, b.add, "base=%s add=%s category=%d", base, add, category)
		require.Equal(t, a.err, b.err)
		require.Equal(t, a.errDetails, b.errDetails)
	}
}
