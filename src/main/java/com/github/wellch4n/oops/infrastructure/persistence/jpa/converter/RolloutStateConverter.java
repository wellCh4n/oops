package com.github.wellch4n.oops.infrastructure.persistence.jpa.converter;

import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import jakarta.persistence.AttributeConverter;
import jakarta.persistence.Converter;

@Converter
public class RolloutStateConverter implements AttributeConverter<RolloutState, String> {

    private static final ObjectMapper OBJECT_MAPPER = new ObjectMapper()
            .configure(DeserializationFeature.FAIL_ON_UNKNOWN_PROPERTIES, false);

    @Override
    public String convertToDatabaseColumn(RolloutState attribute) {
        if (attribute == null) {
            return null;
        }
        try {
            return OBJECT_MAPPER.writeValueAsString(attribute);
        } catch (Exception e) {
            throw new IllegalArgumentException("Failed to serialize rolloutState", e);
        }
    }

    @Override
    public RolloutState convertToEntityAttribute(String dbData) {
        if (dbData == null || dbData.isBlank()) {
            return null;
        }
        try {
            return OBJECT_MAPPER.readValue(dbData, RolloutState.class);
        } catch (Exception e) {
            throw new IllegalArgumentException("Failed to deserialize rolloutState", e);
        }
    }
}
