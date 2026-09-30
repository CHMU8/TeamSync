package com.teamsync.project.application;

import net.sourceforge.pinyin4j.PinyinHelper;
import java.util.Locale;

final class ProjectKeys {
    private ProjectKeys() {}

    static String initials(String name) {
        StringBuilder key = new StringBuilder();
        StringBuilder latin = new StringBuilder();
        for (int offset = 0; offset < name.length();) {
            int codePoint = name.codePointAt(offset);
            offset += Character.charCount(codePoint);
            if (codePoint < 128 && Character.isLetterOrDigit(codePoint)) {
                latin.appendCodePoint(codePoint);
                continue;
            }
            appendLatin(key, latin);
            if (Character.UnicodeScript.of(codePoint) == Character.UnicodeScript.HAN) {
                String[] readings = PinyinHelper.toHanyuPinyinStringArray((char) codePoint);
                if (readings != null && readings.length > 0) key.append(Character.toUpperCase(readings[0].charAt(0)));
            }
        }
        appendLatin(key, latin);
        String result = key.toString();
        return result.isEmpty() ? "P" : result.substring(0, Math.min(result.length(), 12));
    }

    static String candidate(String base, int sequence) {
        String suffix = sequence == 1 ? "" : Integer.toString(sequence);
        return base.substring(0, Math.min(base.length(), 12 - suffix.length())) + suffix;
    }

    private static void appendLatin(StringBuilder key, StringBuilder latin) {
        if (latin.isEmpty()) return;
        String run = latin.toString();
        if (run.equals(run.toUpperCase(Locale.ROOT))) key.append(run);
        else {
            key.append(Character.toUpperCase(run.charAt(0)));
            for (int i = 1; i < run.length(); i++) {
                if (Character.isUpperCase(run.charAt(i)) && Character.isLowerCase(run.charAt(i - 1)))
                    key.append(run.charAt(i));
            }
        }
        latin.setLength(0);
    }
}
