package java

import (
	"strings"
	"testing"
)

func TestReadPomVersionRanges(t *testing.T) {
	const pomXML = `<project>
  <modelVersion>4.0.0</modelVersion>
  <groupId>com.example</groupId>
  <artifactId>demo</artifactId>
  <version>1.0.0</version>
  <dependencies>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>closed</artifactId>
      <version>[2.0,2.14.1]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>closed-spaced</artifactId>
      <version>[2.0, 2.14.1]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>open-lower</artifactId>
      <version>(,2.14.1]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>exclusive-lower</artifactId>
      <version>(2.0,2.14.1]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>hard</artifactId>
      <version>[2.14.1]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>exclusive-upper</artifactId>
      <version>[2.0,2.15.0)</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>unbounded-upper</artifactId>
      <version>[1.5,)</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>snapshot</artifactId>
      <version>[1.0-SNAPSHOT,2.0-SNAPSHOT]</version>
    </dependency>
    <dependency>
      <groupId>org.apache.logging.log4j</groupId>
      <artifactId>plain</artifactId>
      <version>2.17.2</version>
    </dependency>
  </dependencies>
</project>`

	pom := ReadPom(strings.NewReader(pomXML))
	if pom == nil {
		t.Fatal("ReadPom returned nil")
	}
	got := map[string]string{}
	for _, d := range pom.Dependencies {
		got[d.ArtifactId] = d.Version
	}
	want := map[string]string{
		"closed":          "2.14.1",
		"closed-spaced":   "2.14.1",
		"open-lower":      "2.14.1",
		"exclusive-lower": "2.14.1",
		"hard":            "2.14.1",
		"exclusive-upper": "2.0",
		"unbounded-upper": "1.5",
		"snapshot":        "2.0-SNAPSHOT",
		"plain":           "2.17.2",
	}
	if len(got) != len(want) {
		t.Fatalf("dependencies=%d, want %d (%v)", len(got), len(want), got)
	}
	for id, version := range want {
		if got[id] != version {
			t.Errorf("%s version=%q, want %q", id, got[id], version)
		}
	}
}
