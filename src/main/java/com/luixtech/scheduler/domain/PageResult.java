package com.luixtech.scheduler.domain;

import java.util.List;
import java.util.function.Function;

/**
 * Lightweight pagination container replacing Spring Data {@code Page<T>}.
 * Exposes standard JavaBean getters so Thymeleaf expressions such as
 * {@code ${executions.totalPages}}, {@code ${executions.totalElements}},
 * {@code ${executions.number}}, {@code ${executions.content}}, and
 * {@code ${executions.empty}} continue to resolve seamlessly.
 */
public class PageResult<T> {

    private final List<T> content;
    private final int number;
    private final int size;
    private final long totalElements;

    public PageResult(List<T> content, int number, int size, long totalElements) {
        this.content = content == null ? List.of() : List.copyOf(content);
        this.number = Math.max(0, number);
        this.size = Math.max(1, size);
        this.totalElements = Math.max(0L, totalElements);
    }

    public List<T> getContent() {
        return content;
    }

    public boolean isEmpty() {
        return content.isEmpty();
    }

    public int getNumber() {
        return number;
    }

    public int getSize() {
        return size;
    }

    public long getTotalElements() {
        return totalElements;
    }

    public int getTotalPages() {
        return totalElements == 0 ? 0 : (int) Math.ceil((double) totalElements / size);
    }

    public boolean hasPrevious() {
        return number > 0;
    }

    public boolean hasNext() {
        return number + 1 < getTotalPages();
    }

    public <R> PageResult<R> map(Function<? super T, ? extends R> converter) {
        List<R> mapped = content.stream().<R>map(converter).toList();
        return new PageResult<>(mapped, number, size, totalElements);
    }
}
